// A business dialog belongs to the identity that opened it, including work
// which is still decoding an image or refreshing state before opening one.
let generation=0;
export function dialogSession(dialog){
 const token=generation;
 return ()=>token===generation&&(!dialog||(dialog.isConnected&&dialog.open));
}
export function resetDialogSessions(invalidate=()=>{}){
 generation++;
 // Invalidate first: close handlers can resolve pending confirmations.
 invalidate();
 for(const dialog of [...document.querySelectorAll('dialog[open]')].reverse())dialog.close();
}
