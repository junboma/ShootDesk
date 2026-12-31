package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/larksuite/oapi-sdk-go/v3/event/dispatcher/callback"
	larkws "github.com/larksuite/oapi-sdk-go/v3/ws"
)

// Exercise the exact SDK WebSocket -> protobuf frame -> dispatcher -> callback
// -> toast/card response path. This is a local protocol simulation, not proof
// that a real enterprise application's callback subscription is configured.
func TestOfficialSDKWebSocketCardCallbackAndShutdown(t *testing.T) {
	p := testProbe(t)
	result := make(chan *callback.CardActionTriggerResponse, 1)
	gatewayErrors := make(chan error, 1)
	upgrader := websocket.Upgrader{}
	var gateway *httptest.Server
	gateway = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == larkws.GenEndpointUri {
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(&larkws.EndpointResp{Code: 0, Data: &larkws.Endpoint{
				Url:          "ws" + strings.TrimPrefix(gateway.URL, "http") + "/stream?device_id=local&service_id=1",
				ClientConfig: &larkws.ClientConfig{PingInterval: 3600},
			}})
			return
		}
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			gatewayErrors <- err
			return
		}
		defer conn.Close()
		conn.SetReadDeadline(time.Now().Add(5 * time.Second))
		payload, _ := json.Marshal(eventJSON(p))
		frame := &larkws.Frame{Method: int32(larkws.FrameTypeData), Service: 1, Headers: []larkws.Header{
			{Key: larkws.HeaderType, Value: string(larkws.MessageTypeEvent)},
			{Key: larkws.HeaderMessageID, Value: "frame-id"},
			{Key: larkws.HeaderSum, Value: "1"},
			{Key: larkws.HeaderSeq, Value: "0"},
		}, Payload: payload}
		encoded, _ := frame.Marshal()
		if err := conn.WriteMessage(websocket.BinaryMessage, encoded); err != nil {
			gatewayErrors <- err
			return
		}
		for {
			_, data, err := conn.ReadMessage()
			if err != nil {
				gatewayErrors <- err
				return
			}
			var responseFrame larkws.Frame
			if err := responseFrame.Unmarshal(data); err != nil {
				gatewayErrors <- err
				return
			}
			if responseFrame.Method != int32(larkws.FrameTypeData) {
				continue // Ignore the SDK's initial heartbeat.
			}
			var response larkws.Response
			if err := json.Unmarshal(responseFrame.Payload, &response); err != nil {
				gatewayErrors <- err
				return
			}
			var cardResponse callback.CardActionTriggerResponse
			if err := json.Unmarshal(response.Data, &cardResponse); err != nil {
				gatewayErrors <- err
				return
			}
			result <- &cardResponse
			// Keep the peer open until the client tears down the connection.
			conn.ReadMessage()
			return
		}
	}))
	defer gateway.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	client := larkws.NewClient(p.appID, "local-test-secret", larkws.WithDomain(gateway.URL),
		larkws.WithEventHandler(p.dispatcher()), larkws.WithLogger(quietLogger{}), larkws.WithAutoReconnect(false))
	done := make(chan error, 1)
	go func() { done <- client.Start(ctx) }()
	defer client.Close()
	select {
	case response := <-result:
		if response.Toast == nil || response.Toast.Type != "success" || response.Card == nil {
			t.Fatal("SDK did not transmit the callback result")
		}
	case err := <-gatewayErrors:
		t.Fatal(err)
	case err := <-done:
		t.Fatalf("SDK stopped before callback: %v", err)
	case <-ctx.Done():
		t.Fatal("SDK callback timed out")
	}
	stopCtx, stop := context.WithTimeout(context.Background(), time.Second)
	defer stop()
	if err := client.CloseAndWait(stopCtx); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-stopCtx.Done():
		t.Fatal("SDK did not release the WebSocket workers")
	}
}
