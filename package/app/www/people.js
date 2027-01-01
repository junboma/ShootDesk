export const workRoleNames={photographer:'摄影师',makeup:'化妆师',assistant:'助理',videographer:'摄像师',other:'其他岗位'};
export const accessRoleNames={admin:'管理员',coordinator:'接待 / 统筹',member:'普通成员'};
export function workRoles(person){if(person?.mergedInto||!Array.isArray(person?.workRoles))return [];return Object.keys(workRoleNames).filter(role=>person.workRoles.includes(role));}
export const worksAs=(person,role)=>workRoles(person).includes(role);
export const canManage=person=>['admin','coordinator'].includes(person?.role);
export const canRunBusiness=person=>canManage(person)||(typeof person?.businessAccess==='boolean'?person.businessAccess:worksAs(person,'photographer'));
export const nameKey=name=>String(name??'').replace(/\s/gu,'').toLowerCase();
export function duplicatePeople(members){const groups=new Map();for(const m of members){if(m.mergedInto)continue;const key=nameKey(m.name);if(!groups.has(key))groups.set(key,[]);groups.get(key).push(m);}return [...groups.values()].filter(g=>g.length>1);}
export function personLabel(person,members=[]){if(!person)return '未设置';const group=members.filter(m=>!m.mergedInto&&nameKey(m.name)===nameKey(person.name));return group.length>1?`${person.name}（重名 ${group.findIndex(m=>m.id===person.id)+1}）`:person.name;}
// One state/render's projection. Callers rebuild after personnel changes;
// never retain this by array identity or share it across account sessions.
export function createPersonLabels(members=[]){
 const groups=new Map();
 for(const member of members){
  if(member.mergedInto)continue;
  const key=nameKey(member.name);
  if(!groups.has(key))groups.set(key,{count:0,positions:new Map()});
  const group=groups.get(key);group.count++;
  if(!group.positions.has(member.id))group.positions.set(member.id,group.count);
 }
 return person=>{
  if(!person)return '未设置';
  const group=groups.get(nameKey(person.name));
  if(!group||group.count<2)return person.name;
  // Strict ID matching, as in personLabel's findIndex (NaN never equals itself).
  const position=person.id===person.id?group.positions.get(person.id):undefined;
  return `${person.name}（重名 ${position??0}）`;
 };
}
export function roleLabel(person){const access=accessRoleNames[person?.role];return [...(access?[access]:[]),...workRoles(person).map(role=>workRoleNames[role])].join(' · ')||'普通成员';}

export const personBusy=(booking,id)=>booking.photographerId===id||booking.makeupArtistId===id||(booking.assistantIds||[]).includes(id);
