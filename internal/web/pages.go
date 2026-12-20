// pages 提供内联样式与脚本的中文管理页面，不包含任何凭据或外部资源。
package web

const loginPage = `<!DOCTYPE html>
<html lang="zh-CN"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>Repo Wiki 管理登录</title><style>
body{font-family:system-ui,sans-serif;background:#f4f6f8;display:flex;align-items:center;justify-content:center;min-height:100vh;margin:0}
.card{background:#fff;padding:32px;border-radius:10px;box-shadow:0 2px 12px rgba(0,0,0,.1);width:320px}
h1{font-size:18px;margin:0 0 16px}label{display:block;font-size:13px;margin-bottom:6px;color:#333}
input{width:100%;box-sizing:border-box;padding:10px;border:1px solid #ccc;border-radius:6px;font-size:14px}
button{margin-top:16px;width:100%;padding:10px;border:0;border-radius:6px;background:#2563eb;color:#fff;font-size:14px;cursor:pointer}
button:disabled{opacity:.6;cursor:wait}.err{color:#b91c1c;font-size:13px;margin-top:10px;min-height:18px}
</style></head><body><main class="card">
<h1>Repo Wiki 管理登录</h1>
<form id="f"><label for="t">管理令牌</label>
<input id="t" type="password" autocomplete="current-password" required>
<button id="b" type="submit">登录</button><div class="err" id="e"></div></form>
<script>
(function(){var f=document.getElementById("f"),t=document.getElementById("t"),b=document.getElementById("b"),e=document.getElementById("e");
f.addEventListener("submit",function(ev){ev.preventDefault();e.textContent="";b.disabled=true;
fetch("/admin/login",{method:"POST",headers:{"Content-Type":"application/json","X-Requested-With":"repo-wiki-admin"},body:JSON.stringify({token:t.value})})
.then(function(r){return r.json().then(function(d){return {ok:r.ok,d:d};});})
.then(function(x){if(x.ok){location.href="/admin";return;}e.textContent=x.d.error||"登录失败";})
.catch(function(){e.textContent="网络错误，请重试";})
.then(function(){b.disabled=false;});});
})();
</script></main></body></html>`

const adminPage = `<!DOCTYPE html>
<html lang="zh-CN"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>Repo Wiki 管理</title><style>
*{box-sizing:border-box}body{font-family:system-ui,sans-serif;margin:0;background:#f4f6f8;color:#111}
header{background:#1f2937;color:#fff;padding:12px 20px;display:flex;justify-content:space-between;align-items:center}
header h1{font-size:16px;margin:0}main{max-width:960px;margin:20px auto;padding:0 16px}
section{background:#fff;border-radius:10px;padding:18px;margin-bottom:16px;box-shadow:0 1px 6px rgba(0,0,0,.06)}
h2{font-size:15px;margin:0 0 12px}table{width:100%;border-collapse:collapse;font-size:13px}
th,td{padding:8px;border-bottom:1px solid #eee;text-align:left;vertical-align:top}
th{color:#555;font-weight:600}.mono{font-family:ui-monospace,monospace;font-size:12px;word-break:break-all}
input,select,textarea{font-size:14px;padding:8px;border:1px solid #ccc;border-radius:6px}
button{padding:7px 12px;border:0;border-radius:6px;background:#2563eb;color:#fff;font-size:13px;cursor:pointer;margin:0 4px 4px 0}
button.ghost{background:#e5e7eb;color:#111}button.danger{background:#dc2626}button:disabled{opacity:.5;cursor:wait}
.row{display:flex;gap:8px;flex-wrap:wrap;align-items:center}.msg{font-size:13px;min-height:18px;color:#555;margin-top:8px}
.err{color:#b91c1c}.ok{color:#166534}.bar{display:flex;gap:8px;flex-wrap:wrap;align-items:center;margin-bottom:10px}
.bar input[type=text]{flex:1;min-width:160px}.card{border:1px solid #e5e7eb;border-radius:8px;padding:10px;margin-bottom:8px}
.card h3{font-size:14px;margin:0 0 6px}.badge{display:inline-block;background:#eef2ff;color:#3730a3;font-size:12px;padding:1px 6px;border-radius:999px;margin-left:6px}
pre{white-space:pre-wrap;word-break:break-word;background:#f9fafb;padding:8px;border-radius:6px;font-size:12px;max-height:220px;overflow:auto;margin:6px 0 0}
@media(max-width:640px){table,thead,tbody,tr,th,td{display:block}thead{display:none}tr{border-bottom:1px solid #eee;padding:6px 0}td{border:0;padding:4px 0}}
</style></head><body>
<header><h1>Repo Wiki 管理界面</h1><button class="ghost" id="logout">退出登录</button></header>
<main>
<section><h2>新增项目</h2>
<form id="addForm" class="row"><input id="repoPath" type="text" placeholder="服务器上的 Git 仓库根目录绝对路径" style="flex:1;min-width:240px" required>
<button type="submit">添加并扫描</button></form><div class="msg" id="addMsg"></div></section>
<section><h2>项目列表</h2><div class="msg" id="listMsg"></div>
<div style="overflow-x:auto"><table><thead><tr><th>名称</th><th>项目 ID</th><th>文件数 / 文档数</th><th>任务状态</th><th>操作</th></tr></thead>
<tbody id="projects"><tr><td colspan="5">加载中…</td></tr></tbody></table></div></section>
<section id="knowledgeSec" style="display:none"><h2>查看知识 <span class="badge" id="kProj"></span></h2>
<div class="bar"><input id="kQuery" type="text" placeholder="按关键字筛选（标题、路径或正文）">
<select id="kKind"><option value="">全部类型</option><option value="file">源码文件</option><option value="card">知识卡片</option><option value="page">Wiki 页面</option><option value="memory">记忆</option></select>
<button id="kBtn">筛选</button><button id="kSearch" class="ghost">全文搜索</button><button id="kClose" class="ghost">关闭</button></div>
<div class="msg" id="kMsg"></div><div id="kList"></div></section>
</main>
<script>
(function(){
var API="/admin/api",hdr={"Content-Type":"application/json","X-Requested-With":"repo-wiki-admin"},cur=null;
function el(id){return document.getElementById(id);}
function msg(id,text,cls){var x=el(id);x.textContent=text||"";x.className="msg"+(cls?" "+cls:"");}
function esc(s){return String(s==null?"":s).replace(/[&<>"']/g,function(c){return {"&":"&amp;","<":"&lt;",">":"&gt;","\"":"&quot;","'":"&#39;"}[c];});}
function req(method,url,body){return fetch(API+url,{method:method,headers:hdr,body:body?JSON.stringify(body):undefined})
.then(function(r){return r.json().catch(function(){return {};}).then(function(d){if(r.status===401){location.href="/admin";throw new Error("登录已失效");}if(!r.ok){throw new Error(d.error||("请求失败（"+r.status+"）"));}return d;});});}
function setBusy(b){Array.prototype.forEach.call(document.querySelectorAll("button"),function(x){x.disabled=b;});}
function loadProjects(){msg("listMsg","");req("GET","/projects").then(function(d){
var rows=d.projects||[];if(!rows.length){el("projects").innerHTML='<tr><td colspan="5">还没有项目，请先在上方添加 Git 仓库。</td></tr>';return;}
el("projects").innerHTML=rows.map(function(p){
var id=esc(p.project_id);
return '<tr><td>'+esc(p.name)+'</td><td class="mono">'+id+'</td><td>'+esc(p.files)+' / '+esc(p.docs)+'</td><td>'+esc(p.task_status||"idle")+'</td><td>'+
'<button data-act="scan" data-id="'+id+'">增量扫描</button>'+
'<button data-act="rebuild" data-id="'+id+'" class="ghost">重建索引</button>'+
'<button data-act="view" data-id="'+id+'" class="ghost">查看知识</button></td></tr>';
}).join("");}).catch(function(e){msg("listMsg",e.message||"加载失败","err");});}
function act(act,id,btn){
if(act==="view"){openKnowledge(id);return;}
msg("listMsg","正在执行"+(act==="scan"?"增量扫描":"重建索引")+"，请稍候…");setBusy(true);
req("POST","/projects/"+encodeURIComponent(id)+"/"+act,{}).then(function(){msg("listMsg","操作完成","ok");})
.catch(function(e){msg("listMsg",e.message||"操作失败","err");})
.then(function(){setBusy(false);loadProjects();});}
function kindLabel(k){return {file:"源码文件",card:"知识卡片",page:"Wiki 页面",memory:"记忆"}[k]||k;}
function renderItems(items){
if(!items||!items.length){el("kList").innerHTML='<div class="msg">没有匹配的知识。</div>';return;}
el("kList").innerHTML=items.map(function(it){
return '<div class="card"><h3>'+esc(it.title||it.path)+'<span class="badge">'+esc(kindLabel(it.kind))+'</span>'+
(it.status?'<span class="badge">'+esc(it.status)+'</span>':'')+'</h3><div class="mono">'+esc(it.path)+'</div>'+
(it.body?'<pre>'+esc(it.body)+'</pre>':'')+'</div>';
}).join("");}
function openKnowledge(id){cur=id;el("knowledgeSec").style.display="block";el("kProj").textContent=id;el("kQuery").value="";el("kKind").value="";
msg("kMsg","加载中…");el("kList").innerHTML="";
req("GET","/projects/"+encodeURIComponent(id)+"/knowledge?q=&kind=").then(function(d){msg("kMsg","共 "+esc(d.total)+" 条");renderItems(d.items);})
.catch(function(e){msg("kMsg",e.message||"加载失败","err");});}
function filterKnowledge(){if(!cur){return;}msg("kMsg","加载中…");
var q=encodeURIComponent(el("kQuery").value.trim()),k=encodeURIComponent(el("kKind").value);
req("GET","/projects/"+encodeURIComponent(cur)+"/knowledge?q="+q+"&kind="+k).then(function(d){msg("kMsg","共 "+esc(d.total)+" 条");renderItems(d.items);})
.catch(function(e){msg("kMsg",e.message||"加载失败","err");});}
function searchKnowledge(){if(!cur){return;}var q=el("kQuery").value.trim();if(!q){msg("kMsg","请输入搜索关键字","err");return;}
msg("kMsg","搜索中…");req("GET","/projects/"+encodeURIComponent(cur)+"/search?q="+encodeURIComponent(q))
.then(function(d){msg("kMsg","共 "+esc(d.total)+" 条结果");renderItems(d.items);})
.catch(function(e){msg("kMsg",e.message||"搜索失败","err");});}
el("addForm").addEventListener("submit",function(ev){ev.preventDefault();var p=el("repoPath").value.trim();if(!p){return;}
msg("addMsg","正在注册并扫描项目，请稍候…");setBusy(true);
req("POST","/projects",{path:p}).then(function(d){msg("addMsg","已添加并完成扫描："+(d.project&&d.project.name?d.project.name:p),"ok");el("repoPath").value="";})
.catch(function(e){msg("addMsg",e.message||"添加失败","err");})
.then(function(){setBusy(false);loadProjects();});});
el("projects").addEventListener("click",function(ev){var b=ev.target.closest?ev.target.closest("button"):null;if(!b){return;}act(b.getAttribute("data-act"),b.getAttribute("data-id"),b);});
el("kBtn").addEventListener("click",filterKnowledge);el("kSearch").addEventListener("click",searchKnowledge);
el("kClose").addEventListener("click",function(){el("knowledgeSec").style.display="none";cur=null;});
el("logout").addEventListener("click",function(){fetch("/admin/logout",{method:"POST",headers:hdr,body:"{}"}).then(function(){location.href="/admin";});});
loadProjects();
})();
</script></body></html>`
