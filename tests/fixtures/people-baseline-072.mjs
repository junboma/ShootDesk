// Frozen 0.2.72 label semantics; regression and benchmark only.
export const workRoleNames={photographer:'摄影师',makeup:'化妆师',assistant:'助理'};
export const accessRoleNames={admin:'管理员',coordinator:'接待 / 统筹',member:'普通成员'};
export function workRoles(person){if(person?.mergedInto)return [];return Object.keys(workRoleNames).filter(role=>Array.isArray(person?.workRoles)?person.workRoles.includes(role):person?.role===role);}
export const worksAs=(person,role)=>workRoles(person).includes(role);
export const canManage=person=>['admin','coordinator'].includes(person?.role);
export const canShoot=person=>canManage(person)||worksAs(person,'photographer');
export const nameKey=name=>String(name??'').replace(/\s/gu,'').toLowerCase();
export function duplicatePeople(members){const groups=new Map();for(const m of members){if(m.mergedInto)continue;const key=nameKey(m.name);if(!groups.has(key))groups.set(key,[]);groups.get(key).push(m);}return [...groups.values()].filter(g=>g.length>1);}
export function personLabel(person,members=[]){if(!person)return '未设置';const group=members.filter(m=>!m.mergedInto&&nameKey(m.name)===nameKey(person.name));return group.length>1?`${person.name}（重名 ${group.findIndex(m=>m.id===person.id)+1}）`:person.name;}
export function roleLabel(person){const access=accessRoleNames[person?.role];return [...(access?[access]:[]),...workRoles(person).map(role=>workRoleNames[role])].join(' · ')||'普通成员';}

export const personBusy=(booking,id)=>booking.photographerId===id||booking.makeupArtistId===id||(booking.assistantIds||[]).includes(id);
