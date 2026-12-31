const failures={
 SEARCH_KEY_MISSING:'地点搜索需要服务端Web服务Key。请管理员打开设置中的“天气与地点搜索”完成配置；地图显示仍使用Web端JS Key。',
 MAP_NETWORK_ERROR:'NAS无法连接高德地点搜索服务，请检查NAS出网连接后重试。',
 MAP_UPSTREAM_HTTP:'高德地点搜索服务暂不可用，请稍后重试。',
 MAP_INVALID_RESPONSE:'高德地点搜索返回了无效响应，请稍后重试。',

 SERVICE_NOT_AVAILABLE:'当前 Key 没有相应服务权限，或高德暂不支持本次请求。请管理员核对地点搜索服务授权。',
 INVALID_USER_IP:'高德拒绝了当前服务器的出口 IP，请管理员核对 Key 的 IP 白名单。',
 INVALID_USER_KEY:'高德未接受当前 Key。请管理员确认 Key 未停用，并填写 Web端（JS API）Key。',
 USERKEY_PLAT_NOMATCH:'Key 平台不匹配：地图需要 Web端（JS API）Key，不能填写天气使用的 Web服务 Key。',
 INVALID_USER_SCODE:'地图安全密钥校验失败。请管理员核对当前地图 Key 配套的安全密钥并重新保存。',
 INVALID_USER_DOMAIN:'当前访问域名未通过高德白名单校验。请管理员检查地图 Key 的域名白名单。',
 USERKEY_RECYCLED:'当前地图 Key 已被回收，请管理员更换有效的 Web端（JS API）Key。',
 INSUFFICIENT_PRIVILEGES:'当前 Key 未获得地点搜索服务权限，请管理员在高德控制台检查服务授权。',
 DAILY_QUERY_OVER_LIMIT:'高德地点服务当日额度不足，请稍后重试或核对服务额度。',
 USER_DAILY_QUERY_OVER_LIMIT:'高德地点服务当日额度不足，请稍后重试或核对服务额度。',
 CUQPS_HAS_EXCEEDED_THE_LIMIT:'高德请求过于频繁，请稍后再次搜索。',
 INVALID_PARAMS:'搜索参数未被高德接受，请检查城市名称并更换地点关键词。'
};
export function mapFailureMessage(result,service='map'){
 const raw=typeof result==='string'?result:String(result?.info||result?.message||result?.error||'');
 const numbers={'10001':'INVALID_USER_KEY','10002':'SERVICE_NOT_AVAILABLE','10005':'INVALID_USER_IP','10006':'INVALID_USER_DOMAIN','10008':'INVALID_USER_SCODE','10009':'USERKEY_PLAT_NOMATCH'};
 const code=Object.keys(failures).find(code=>raw.includes(code))||numbers[String(result?.infocode||(/^\d{5}$/.test(raw)?raw:''))];
 if(service==='search'&&(code==='INVALID_USER_KEY'||code==='USERKEY_PLAT_NOMATCH'))return `地点搜索需要Web服务类型的Key，请核对“天气与地点搜索”的Key及地点搜索权限。不能使用地图的Web端JS Key。（${code}）`;
 if(!code&&/^[A-Z][A-Z_]{2,63}$/.test(raw))return `地点服务返回错误（${raw}）。请管理员按此错误码核对高德服务配置。`;
 return code?`${failures[code]}（${code}）`:'地点搜索暂不可用。请检查网络、地图 Key 的服务权限及配置后重试；地图点选仍可使用。';
}
