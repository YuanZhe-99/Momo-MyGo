'use strict'
const $ = id => document.getElementById(id)
const escapeText = text => String(text).replace(/[&<>"']/g, c => ({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]))
const paths = {
  play:'M6 4a1 1 0 0 1 1.5-.9L21 11a1.1 1.1 0 0 1 0 2L7.5 20.9A1 1 0 0 1 6 20Z',
  pause:'M6 4h3v16H6ZM15 4h3v16h-3Z',
  mute:'M3 9v6h5l5 4V5L8 9Zm14 1 5 5m0-5-5 5',
  sound:'M2 9v6h5l5 4V5L7 9Zm14-1a6 6 0 0 1 0 8m3-11a10 10 0 0 1 0 14',
  expand:'M3 9V4h6m6 0h6v5M3 15v5h6m6 0h6v-5',
  shrink:'M3 9h6V3m6 0v6h6M3 15h6v6m6 0v-6h6',
  ahead:'M16 2l4 4-4 4m3-4a9 9 0 1 0 2 9M8 12h1v5m6-3q0-4-3-2v4q3 2 3-2Z',
  behind:'M8 2 4 6l4 4M5 6a9 9 0 1 1-2 9m5-3h1v5m6-3q0-4-3-2v4q3 2 3-2Z',
  rail:'M4 4h16q2 0 2 2v12q0 2-2 2H4q-2 0-2-2V6q0-2 2-2Zm10 0v16m3-11h2m-2 4h2',
  computer:'M4 3h16q2 0 2 2v10q0 2-2 2H4q-2 0-2-2V5q0-2 2-2ZM12 17v4m-4 0h8',
  phone:'M7 2h10q2 0 2 2v16q0 2-2 2H7q-2 0-2-2V4q0-2 2-2Zm4 17h2',
  help:'M22 12A10 10 0 1 1 2 12a10 10 0 1 1 20 0ZM9 9a3 3 0 1 1 4.7 2.5Q12 12.5 12 14m0 3h.01',
  panel:'M4 4h16q2 0 2 2v12q0 2-2 2H4q-2 0-2-2V6q0-2 2-2Zm5 1v14',
  home:'M3 10 12 3l9 7v9a2 2 0 0 1-2 2h-4v-7H9v7H5a2 2 0 0 1-2-2Z',
  film:'M4 3h16q1 0 1 1v16q0 1-1 1H4q-1 0-1-1V4q0-1 1-1Zm3 0v18M17 3v18M3 8h4m10 0h4M3 16h4m10 0h4M3 12h18',
  heart:'M20.6 5.8a5.5 5.5 0 0 0-7.8 0l-.8.9-.9-.9a5.5 5.5 0 0 0-7.8 7.8l8.7 8 8.6-8a5.5 5.5 0 0 0 0-7.8Z',
  history:'M3 11a9 9 0 1 1 2 7M3 5v6h6m3-4v5l3 2',
  compass:'M22 12A10 10 0 1 1 2 12a10 10 0 1 1 20 0Zm-5-5-3 7-7 3 3-7Z',
  globe:'M22 12A10 10 0 1 1 2 12a10 10 0 1 1 20 0ZM2 12h20M12 2q-8 10 0 20 8-10 0-20Z',
  download:'M12 3v12m-5-5 5 5 5-5M3 16v3q0 2 2 2h14q2 0 2-2v-3',
  review:'M9 5H6q-2 0-2 2v12q0 2 2 2h12q2 0 2-2V7q0-2-2-2h-3M9 3h6v4H9ZM8 14l3 3 5-6',
  folder:'M3 6q0-2 2-2h5l2 3h7q2 0 2 2v9q0 2-2 2H5q-2 0-2-2ZM3 10h18',
  copies:'M9 9h12v12H9ZM15 6V3H3v12h3',
  source:'M3 6a9 3 0 1 0 18 0 9 3 0 1 0-18 0Zm0 0v12a9 3 0 0 0 18 0V6M3 12a9 3 0 0 0 18 0',
  sync:'M20 9a8.6 8.6 0 0 0-15-3L3 9m0-5v5h5M4 15a8.6 8.6 0 0 0 15 3l2-3m0 5v-5h-5',
  sparkle:'M10 3c1 7 2 8 8 9-6 1-7 2-8 9-1-7-2-8-8-9 6-1 7-2 8-9Zm9 0v5m-2.5-2.5h5',
  user:'M16 7a4 4 0 1 1-8 0 4 4 0 0 1 8 0ZM4 21v-2c0-7 16-7 16 0v2',
  settings:'M9 3h6l.6 2.8 2.3 1.3 2.8-.6 2 4.3-2.2 2 .1 2.3 1 2.4-3.8 3-2.4-1.6-2.8.7-2 2-4-1.5-.1-2.4-2.2-2-2.5-.3-.6-4.5 2.3-1.3L5 7.3 5 5l4-2ZM15.5 12a3.5 3.5 0 1 1-7 0 3.5 3.5 0 0 1 7 0Z',
  search:'M18 10.5A7.5 7.5 0 1 1 3 10.5a7.5 7.5 0 0 1 15 0Zm-2 5.5 5 5',
  language:'M2 5h13M8 2v3m4 0q-2 9-9 12m2-8q2 4 6 6m1 6 5-12 5 12m-8-4h6',
  filter:'M3 7h4m4 0h10M3 17h10m4 0h4M11 7a2 2 0 1 1-4 0 2 2 0 1 1 4 0Zm6 10a2 2 0 1 1-4 0 2 2 0 1 1 4 0Z',
  left:'m15 5-7 7 7 7',right:'m9 5 7 7-7 7',down:'m5 9 7 7 7-7',back:'m11 5-7 7 7 7M4 12h16',
  grid:'M3 3h7v7H3ZM14 3h7v7h-7ZM3 14h7v7H3ZM14 14h7v7h-7Z',
  check:'m4 12 5 5L20 6',close:'M5 5l14 14M19 5 5 19',
  eyes:'M2 12q10-16 20 0-10 16-20 0ZM15 12a3 3 0 1 1-6 0 3 3 0 1 1 6 0Z',
  private:'M3 3l18 18M10 5q7-2 12 7-1 3-4 5M6 7q-3 2-4 5 5 9 14 6M10 10a3 3 0 0 0 4 4',
  pair:'M9 17H4a2 2 0 0 1-2-2V5q0-2 2-2h12q2 0 2 2v1M7 17v4m-3 0h6M15 9h5q1.5 0 1.5 1.5v10Q21.5 22 20 22h-5q-1.5 0-1.5-1.5v-10Q13.5 9 15 9Zm2 10h1',
  arrow:'M8 5h12v12m0-12L5 20',sort:'M8 4v16m-4-4 4 4 4-4M13 5h8m-8 5h6m-5 5h3'
}
const icon = name => `<svg viewBox="0 0 24 24" aria-hidden="true"><path d="${paths[name]}"/></svg>`
const button = (action,value,html,cls='',attr='') => `<button type="button" data-do="${action}" data-value="${escapeText(value)}" class="${cls}" ${attr}>${html}</button>`
const tool = (action,name,label,cls='') => button(action,'',icon(name),`icon ${cls}`,`aria-label="${label}" title="${label}"`)
const title = (txt,n='') => `<h2>${escapeText(txt)}${n===''?'':`<span class="count">${n} 部</span>`}</h2>`
const segment = (action,items,active) => `<div class="switch">${items.map(v=>button(action,v,escapeText(v),v===active?'chosen':'',`aria-pressed="${v===active}"`)).join('')}</div>`
const search = (id,label,text='') => `<form class="search" id="${id}" role="search">${icon('search')}<input type="search" autocomplete="off" placeholder="${label}" aria-label="${label}" maxlength="60" value="${escapeText(text)}"></form>`
const sources = ['MissAV','Jable']
const categories = {
  类型:'剧情 旅行 动画 纪录片 科幻 音乐 悬疑 冒险 爱情 自然 短片 家庭 青春 美食 奇幻 人文 喜剧 运动 公路电影 城市生活 独立制作 舞台艺术 复古 怀旧 历史 文艺 海洋 轻松 户外 文化探索'.split(' '),
  人物:'林小满 江栖迟 季南风 钟远舟 雨宫澄 山田星野 柳川遥 山崎阳 叶原 枫夏 井上绘 章回 林河 小町明 山本桥 深津柚 月野铃 千叶海'.split(' '),
  厂商:'远岸影业 弦月映画 风铃工作室 折纸影像 暮色制作 海岛制片厂 无声放映室 夏夜映画社 旷野工作室 远行影业 三色映画 南方列车 双叶影像 叶脉影业 深林制作所 观潮影像'.split(' '),
  标签:'清晨 远行 入夜 小镇 归途 散步 夏日 漫游 城市印象 周末 海边 山林 深冬 夏末 黄昏 星夜 星空 故事'.split(' ')
}
const names = [
  '灯塔以南 末班车开往夏天 森林里的来信 星图之外 荒原的回声 雨夜失物所 风停在湖心 北国小屋 纸月下的庭院 鲸落之前 沿途有光 桥的另一端',
  '飞越港湾 四点半的站台 昨日山谷 天文台的夏夜 日落随行 她的红伞 浅滩之上 融雪的声音 柿子红的时候 深蓝之歌 在路上的春天 等夜色过河',
  '离岛风声 电车与晚霞 苔藓日记 午夜观测者 沙丘彼岸 霓虹尽头 岸边独白 冬夜微光 枫叶与猫 潜行者的梦 失落的里程 燃烧的天际线',
  '蓝色的信号 无名站 春天的厨房 夜空备忘录 碎金之地 城南漫步 湖畔旧事 落雪之前 南院记忆 穿过暖流 一路向西 紫色潮汐',
  '潮湿的六月 夏日慢车 青山归客 远方的讯息 风之印 夜行电台 无人小舟 白昼以北 穿过回廊 追鲸日记 逆风十里 灯火相望',
  '风从海面吹来 车窗里的倒影 在树林边醒来 银河纪事 长途跋涉 街角咖啡店 清晨的渡船 低温的春天 山寺晚钟 蓝色水面 旧车与远方 大桥往事'
].map(s=>s.split(' '))
const palette = [0,1,2,3,4,5,6,7,8,9,10,11]
const pad=n=>String(n).padStart(2,'0')
const posters=names.flatMap((row,r)=>row.map((name,i)=>{
  const n=r*12+i, duration=41+(n*43+57)%98, day= new Date(Date.UTC(2026,11,28-Math.floor(n/3)))
  const date=`${pad(day.getUTCMonth()+1)}-${pad(day.getUTCDate())}`
  return {id:n,name,art:palette[i],code:`${['SEA','NTS','GRN','LUX','SND','NEO','MSL','NTH','AKI','BLU','TRV','BAY'][i]}-${213+7*n}`,
    image:`art/${pad(i)}.webp`, duration, time:`${Math.floor(duration/60)}:${pad(duration%60)}:${pad((n*13+14)%60)}`,date,
    tags:Object.fromEntries(Object.entries(categories).map(([kind,entries])=>[kind,Array.from(new Set([entries[n%entries.length],entries[(i*5+r+4)%entries.length],entries[(n+10)%entries.length]]))]))}
}))
const channels = src => src==='MissAV'?['发现','新片','热门','中文字幕','分类']:['发现','新片','热门','分类']
const defaults = {src:sources[0],tab:'发现',category:'',kind:'类型',query:'',dir:'',sort:'默认排序',duration:'不限',period:'周榜',newest:'上架',favoriteSource:'全部',lang:'跟随应用',strict:false,item:''}
const favorites = ['MissAV:1','Jable:11','MissAV:6','MissAV:8']
const makeDevice = () => ({...defaults,saved:new Map(favorites.map((key,i)=>[key,4-i])),views:new Map(),history:[],priv:false,returned:{},positions:new Map(),watching:false,full:false,hiddenRail:false,paused:false,volume:.68,quality:'1080p',speed:1})
const devices = [makeDevice(),makeDevice()]
let index=innerWidth<600?1:0, connected=true, ordinal=5, pending=new Map(), timer, prevFocus, original
let state=devices[index],animation,frameTime,hideHUD
const keyOf = (src,id) => src+':'+id
const isFavorite=()=>state.tab==='在线收藏'
const inDirectory=()=>state.tab==='分类'&&!state.category
const viewKey = () => JSON.stringify(Object.keys(defaults).filter(k=>k!=='dir').map(k=>state[k]))
const createView = () => ({page:1,entries:new Map(),x:0,y:0,max:1})
function view(){
  const k=viewKey()
  if(!state.views.has(k)) state.views.set(k,createView())
  return state.views.get(k)
}
const current = () => view().entries.get(view().page)
const currentShell = () => Object.fromEntries(Object.keys(defaults).map(k=>[k,state[k]]))
function remember(){
  const v=view(),y=$('results').scrollTop
  v.y=y
  if($('quick')) v.x=$('quick').scrollLeft
  if(current()) current().y=y
}
function go(change,reset=false,back=true){
  remember()
  if(!state.item&&state.tab!=='搜索'&&state.tab!=='分类')state.returned[state.src+state.tab]=currentShell()
  if(back) state.history.push(currentShell())
  Object.assign(state,change)
  if(reset) {view().page=1; view().y=0; if(current())current().y=0}
  render()
}
function previous(){
  if(state.watching){
    if(state.full){toggleFull();return}
    state.watching=false;render();return
  }
  const place=state.history.pop()
  if(place) go(place,false,false)
  else chooseTab('发现')
}
function jumpTo(screen){
  if(screen===0){
    state.full=false;state.watching=false
    if(!state.item&&!isFavorite())return
    const pos=state.history.findLastIndex(p=>!p.item&&p.tab!=='在线收藏')
    const last=state.history[pos]||defaults
    state.history.length=Math.max(0,pos)
    go(last,false,false);return
  }
  if(!state.item)detail(keyOf(state.src,0))
  if(!state.item)return
  if(screen===1&&state.watching){state.full=false;state.watching=false;render()}
  if(screen===2&&!state.watching)begin()
}
function chooseTab(tab){
  if(!state.item&&tab===state.tab&&!state.category && !state.query) return
  const existing=state.returned?.[state.src+tab]
  go(existing||{tab,item:'',category:'',kind:'类型',query:'',dir:'',sort:'默认排序',duration:'不限'})
}
function notify(message){
  clearTimeout(timer)
  $('notice').textContent=message
  $('notice').classList.add('on')
  timer=setTimeout(()=>$('notice').classList.remove('on'),1950)
}
function fit(){
  const stage=$('stage'),shell=$('shell')
  shell.classList.toggle('phone',index===1)
  shell.classList.toggle('landscape',index===1&&state.full)
  shell.style.cssText=''
  if(index===0 && stage.clientWidth<900){
    const scale=Math.min(stage.clientWidth/1240,stage.clientHeight/780)
    shell.style.cssText=`width:1240px;height:${Math.min(1000,stage.clientHeight/scale)}px;flex:none;transform:scale(${scale})`
  }
}
function reviewBar(){
  $('jump').innerHTML=['列表','详情','观看'].map((v,i)=>button('jump',i,v,Number(state.watching?2:state.item?1:0)===i?'here':'')).join('')
  $('device').innerHTML=['桌面','手机'].map((v,i)=>button('device',i,icon(i?'phone':'computer')+v,i===index?'chosen':'',`aria-pressed="${i===index}"`)).join('')
  $('link').innerHTML=`<i class="dot ${connected?'':'off'}"></i>${connected?'已连接':'已离线'}<span class="wide">${connected?'· 模拟断开':'· 恢复连接'}</span>`
  $('link').title=connected?'模拟两台设备断开连接':'恢复连接并同步更改'
  $('link').classList.toggle('off',!connected)
  $('help').innerHTML=icon('help')
}
function navigation(){
  const nav=[['home','首页'],['film','媒体库'],['heart','收藏'],['history','观看历史'],['compass','探索'],['globe','在线'],['download','下载中心'],['','管理'],['review','待审核'],['folder','整理'],['copies','重复影片'],['source','来源'],['sync','同步'],['sparkle','AV1 优化']]
  const navButton=([img,label],mobile=false)=>{
    if(!img)return `<h4>${label}</h4>`
    const action=label==='在线'?'online':label==='收藏'?'favorites':label==='同步'?'sync':'outside'
    const selected=isFavorite()?label==='收藏':label==='在线'
    return button(action,label,mobile?`<span>${icon(img)}</span>${label}`:`${icon(img)}<span>${label}</span>`,selected?'selected':'',`title="${label}"`)
  }
  $('side').innerHTML=`<div class="brand"><img alt="" src="momo.png"><span>Momo MyGo</span></div><div class="sidenav">${nav.map(n=>navButton(n)).join('')}</div>
    <div class="sidefoot">${button('sync','',icon('pair')+'<span>我的设备</span><i class="dot '+(connected?'':'off')+'"></i>','',`title="${connected?'两台设备已连接':'设备已离线'}"`)}${navButton(['settings','设置'])}</div>`
  $('bottom').innerHTML=[nav[1],nav[5],nav[2],['download','下载'],['user','我的']].map(n=>navButton(n,true)).join('')
  const back=inDirectory()||state.tab==='搜索'||state.tab==='分类'&&state.category
  const sourceButton=button('source','',`<span class="mark ${state.src==='Jable'?'j':''}">${state.src[0]}</span>${state.src}${icon('down')}`,'source','title="切换来源"')
  $('titlebar').innerHTML=`${back?tool('back','back','返回'):''}<h1>${isFavorite()?'在线收藏':'在线'}</h1>${isFavorite()?'':sourceButton}<div class="grow"></div>
    ${isFavorite()?'':`<div class="desk">${search('find','搜索片名、作品代码或人物',state.query)}</div>`}
    <div class="title-actions">${isFavorite()?syncButton():tool('search','search','搜索','mobile')+tool('language','language','网站语言')+tool('refresh','sync','刷新当前页','desk')}${tool('privacy',state.priv?'private':'eyes','隐私模糊')}</div>`
  $('channels').innerHTML=isFavorite()?`<div class="tabs hrow">${['全部',...sources].map(v=>button('favSource',v,v,state.favoriteSource===v?'active':'')).join('')}</div>${button('online','',icon('back')+'回到在线','favs-link')}`:
    `<div class="tabs hrow">${channels(state.src).map(v=>button('channel',v,v,state.tab===v?'active':'',`aria-pressed="${state.tab===v}"`)).join('')}</div>
    ${button('favorites','',icon('heart')+`在线收藏 <b>${state.saved.size}</b>`,'favs-link')}`
}
function syncButton(){
  return button('sync','',icon('pair')+(connected?'已同步':pending.size?`${pending.size} 项待同步`:'设备离线'),'sync '+(connected?'':'pending'),'title="收藏同步状态"')
}
function quickbar(){
  const list=['全部',...categories.类型.slice(0,18)]
  return `<div class="quickbar"><div id="quick" class="hrow" tabindex="0" aria-label="快捷分类，可滚轮横移">${list.map(v=>button('quick',v,`<span>${v}</span>`,(state.category||'全部')===v?'active':'',`aria-pressed="${(state.category||'全部')===v}"`)).join('')}</div>
    <div class="arrows">${tool('prevRow','left','向左滚动')}${tool('nextRow','right','向右滚动')}</div>${button('directory','',icon('grid')+'<span>全部分类</span>','directory','aria-label="全部分类" title="全部分类"')}</div>`
}
function terms(){
  const visible=categories[state.kind].filter(v=>v.includes(state.dir.trim()))
  $('terms').innerHTML=visible.map(v=>button('term',v,`<span>${v}</span>${icon('right')}`,'term',`title="${v}"`)).join('')||empty('没有匹配的分类','清空搜索','clearDir')
}
function empty(message,label,action){return `<div class="empty">${icon(isFavorite()?'heart':'search')}<h3>${message}</h3>${button(action,'',label,'secondary')}</div>`}
function directory(){
  const kinds=state.src==='MissAV'?['类型','人物','厂商']:['类型','标签','人物']
  $('content').innerHTML=`<div class="directory-head">${segment('kind',kinds,state.kind)}${search('dirFind',`查找${state.kind}`,state.dir)}</div><div class="listhead">${title('全部'+state.kind)}</div><div class="terms" id="terms"></div>`
  terms()
  $('pages').innerHTML=''
}
function allItems(){
  if(isFavorite())return Array.from(state.saved).sort((a,b)=>b[1]-a[1]).map(([key])=>{const [src,id]=key.split(':');return {...posters[id],src}}).filter(v=>state.favoriteSource==='全部'||v.src===state.favoriteSource)
  const offset=(state.src==='Jable'?7:0)+({'发现':0,'热门':{日榜:8,周榜:16,月榜:25}[state.period],'新片':state.newest==='上架'?4:9,'中文字幕':17}[state.tab]||0)
  const display=posters.map((item,n)=>posters[Math.floor(n/12)*12+(n+5*Math.floor(n/12))%12])
  let list=display.slice(offset).concat(display.slice(0,offset))
  if(state.tab==='中文字幕') list=list.filter(v=>v.id%3!==1)
  if(state.category)list=list.filter(v=>v.tags[state.kind].includes(state.category))
  if(state.query)list=list.filter(v=>[v.name,v.code,...v.tags.人物].some(t=>t.toLowerCase().includes(state.query.toLowerCase())))
  return list.map(v=>({...v,src:state.src}))
}
function card(f){
  const key=keyOf(f.src,f.id),liked=state.saved.has(key)
  const label=state.priv?'已隐藏':f.name
  return `<article class="card" data-id="${key}">${button('detail',key,`<img src="${f.image}" alt=""><span class="duration">${f.time}</span>`,'art',`aria-label="查看${label}"`)}
   <div class="label">${button('detail',key,label,'',`title="${label}"`)}${button('heart',key,icon('heart'),`heart ${liked?'liked':''}`,`aria-pressed="${liked}" aria-label="${liked?'取消收藏':'收藏'}${label}" title="${liked?'取消收藏':'收藏'}"`)}</div>
   <div class="meta">${state.priv?'••••':`${f.code}<i></i>${isFavorite()?f.src:f.date+(state.tab==='新片'&&state.newest==='发行'?' 发行':' 上架')}`}</div></article>`
}
function pageEntry(){
  const v=view(),size=12
  if(isFavorite()){
    const entries=allItems()
    v.page=Math.min(v.page,Math.max(1,Math.ceil(entries.length/size)))
    return {cards:entries.slice((v.page-1)*size,v.page*size),next:v.page*size<entries.length}
  }
  if(!current()){
    const list=allItems(),end=v.page*size
    let cards=list.slice(end-size,end)
    if(state.duration!=='不限')cards=cards.filter(f=>state.duration==='60 分钟以内'?f.duration<=60:state.duration==='60 至 90 分钟'?f.duration>60&&f.duration<=90:f.duration>90)
    if(state.sort==='片名')cards.sort((x,y)=>x.name.localeCompare(y.name,'zh-Hans'))
    if(state.sort==='时长')cards.sort((x,y)=>y.duration-x.duration)
    v.entries.set(v.page,{cards,next:end<list.length,y:0})
  }
  v.max=Math.max(v.max,v.page+(current().next?1:0))
  return current()
}
function paging(entry){
  const v=view(),p=v.page,max=isFavorite()?Math.ceil(allItems().length/12):v.max
  if(max<=1){$('pages').innerHTML='';return}
  const first=Math.max(1,Math.min(p-1,max-3)),last=Math.min(max,first+3)
  const number=i=>button('page',i,i,i===p?'now':v.entries.has(i)?'visited':'',`aria-label="第 ${i} 页" ${i===p?'aria-current="page"':''} title="第 ${i} 页${v.entries.has(i)?' · 已缓存':''}"`)
  const prev=button('page',p-1,icon('left')+'<span>上一页</span>','paging',`aria-label="上一页" ${p===1?'disabled':''}`)
  const next=button('page',p+1,'<span>下一页</span>'+icon('right'),'paging',`aria-label="下一页" ${!entry.next?'disabled':''}`)
  const pages=Array.from({length:last-first+1},(_,i)=>number(first+i)).join('')
  $('pages').innerHTML=`<span class="pageinfo">第 ${p} 页 · 本页 ${entry.cards.length} 部</span>${prev}${first>1?number(1)+(first>2?'<span>…</span>':''):''}${pages}${next}${v.entries.size>1?`<span class="cache"><i></i>已缓存 ${v.entries.size} 页</span>`:''}`
}
function list(){
  const e=pageEntry(),favorites=isFavorite()
  const heading=favorites?'最近收藏':state.category||(state.query?'“'+state.query+'”':({'热门':'热门影片','新片':'最新'+state.newest,'中文字幕':'中文字幕'}[state.tab]||'最新上架'))
  let options=''
  if(state.tab==='热门'&&state.src==='MissAV')options=segment('period',['日榜','周榜','月榜'],state.period)
  else if(state.tab==='新片'&&state.src==='MissAV')options=segment('newest',['上架','发行'],state.newest)
  const layout=state.tab==='发现'?quickbar():state.tab==='分类'?`<div class="row" style="margin-bottom:15px">${button('directory','',icon('grid')+'全部分类','action')}${icon('right')}<span class="faint">${state.kind}</span></div>`:''
  const sort=button('sort','',icon('sort')+`<span>${state.sort}</span>`,'action '+(state.sort==='默认排序'?'':'active'))
  const filter=button('filter','',icon('filter')+(state.duration==='不限'?'筛选':'筛选 1'),'action '+(state.duration==='不限'?'':'active'))
  $('content').innerHTML=layout+`<div class="listhead">${title(heading,favorites?allItems().length:'')}<div class="grow"></div>${options}${favorites?'':options?filter:sort+filter}</div>
    <div class="grid">${e.cards.map(card).join('')||empty(favorites?'还没有收藏影片':e.next?'本页没有匹配的影片':'没有匹配的影片',favorites?'去逛逛':'清除条件',favorites?'online':'reset')}</div>`
  paging(e)
}
function arrowState(){
  const el=$('quick')
  if(!el)return
  const max=el.scrollWidth-el.clientWidth
  document.querySelector('[data-do=prevRow]').disabled=el.scrollLeft<1
  document.querySelector('[data-do=nextRow]').disabled=el.scrollLeft>=max-1
}
function render(){
  cancelAnimationFrame(animation);clearTimeout(hideHUD)
  fit();reviewBar();navigation()
  $('watch').hidden=!state.watching
  $('shell').classList.toggle('viewing',state.watching)
  $('shell').classList.toggle('movie',!!state.item)
  if(!state.watching)$('watch').replaceChildren()
  $('shell').classList.toggle('blur',state.priv)
  if(state.item)moviePage();else if(inDirectory())directory();else list()
  $('results').scrollTop=current()?.y??view().y
  if(state.watching)watchPage()
  if($('quick')){
    $('quick').scrollLeft=view().x
    $('quick').onscroll=arrowState
    arrowState()
  }
  for(const el of document.querySelectorAll('.hrow')){
    el.addEventListener('wheel',event=>{
      if(event.ctrlKey||event.metaKey||Math.abs(event.deltaX)>=Math.abs(event.deltaY))return
      const max=el.scrollWidth-el.clientWidth,delta=event.deltaY*(event.deltaMode===1?19:event.deltaMode===2?el.clientWidth:1)
      if(max<1||delta<0&&el.scrollLeft<1||delta>0&&el.scrollLeft>=max-1){
        if(el.closest('#results')){event.preventDefault();$('results').scrollTop+=delta}
        return
      }
      event.preventDefault()
      el.scrollLeft=Math.max(0,Math.min(max,el.scrollLeft+delta))
    },{passive:false})
  }
  const active=document.querySelector('.tabs .active')
  if(active&&active.offsetLeft+active.clientWidth>active.parentNode.clientWidth) active.parentNode.scrollLeft=active.offsetLeft
}

function showSheet(label,html){
  if($('scrim').hidden) prevFocus=document.activeElement
  $('scrim').hidden=false
  $('sheet').innerHTML=`<div class="row dialog-head"><h2 id="dialog-title">${escapeText(label)}</h2>${tool('close','close','关闭')}</div>${html}`
  $('sheet').scrollTop=0
  for(const el of document.querySelectorAll('#side,main,#review,#watch'))el.inert=true
  ;($('sheet').querySelector('input[type=search],.checked')||$('sheet').querySelector('button')).focus({preventScroll:true})
}
function closeSheet(){
  $('scrim').hidden=true
  for(const el of document.querySelectorAll('#side,main,#review,#watch'))el.inert=false
  $('sheet').replaceChildren()
  prevFocus?.focus({preventScroll:true})
}
function choices(action,values,selected,sub=''){
  return values.map((v,i)=>button(action,v,escapeText(v)+(sub&&sub[i]?`<small>${sub[i]}</small>`:'')+`<span class="mark">${selected===v?icon('check'):''}</span>`,'choice '+(v===selected?'checked':''),`aria-pressed="${v===selected}"`)).join('')
}
function showFavoriteSync(){
  showSheet('收藏同步',`<p>${connected?'两台设备都能看到已收藏的影片。':pending.size?`有 ${pending.size} 项更改保留在本机，设备重新连接后会自动同步。`:'设备断开期间仍可以增删收藏。'}</p>`+
    devices.map((d,i)=>`<div class="row statusrow">${icon(i?'phone':'computer')}<span>${i?'手机':'电脑'}${i===index?' · 本机':''}</span><span class="grow"></span><span class="faint">${d.saved.size} 部</span><i class="dot ${connected||i===index?'':'off'}"></i></div>`).join('')+
    `<p class="tiny">只在配对设备间同步收藏条目。网站登录、浏览记录和播放地址留在各自设备上。</p>`+button('link','',connected?'模拟断开设备':'恢复连接并同步','secondary widebtn'))
}
function detail(key){
  if(state.priv){notify('请先关闭隐私模糊');return}
  state.full=false;state.watching=false
  go({item:key},true)
}
const summaries=[
  '离开海岛十年后，林小满带着一卷没有冲洗的胶片回到故乡。她沿着灯塔以南的海岸，寻找相片里那艘迟迟没有靠岸的船。',
  '夏天最后一班电车抵达小城。两个久未见面的朋友决定沿着铁路线，再走一遍上学时的路。',
  '一间即将停业的林中邮局，收到一封写给未来的信。年轻的邮递员踏上了最后一次投递的旅途。',
  '守在山顶的两位观测员，第一次在同一片星空下找到了彼此的故乡。',
  '一支三人录音小队穿越沙海，寻找早已消失在地图上的村落。他们只能靠一盘录音带辨认方向。',
  '每当下雨，这间街角小店便多出一把红伞。失物招领处的新职员决定找出伞的主人。',
  '一艘小帆船停在静止的湖面上。没有风的午后，父女二人终于谈起了多年前的那场比赛。',
  '初雪封住了山路。小屋里的几位旅人围坐在一起，各自讲起了冬天的故事。',
  '庭院里的枫树一夜变红。整理老屋时，青年在窗棂后发现了一本未完成的画集。',
  '研究员在深海中记录下一段陌生的鲸歌，沿着洋流追寻它的足迹。',
  '一辆旧车，一台收音机。两个老朋友驾驶着修好的小车，沿途探访曾经的公路驿站。',
  '城市的两岸点亮了灯火。渡轮停航前的最后一天，年轻的船员接到了一位特别的乘客。'
]
function selectedMovie(){
  const [src,id]=state.item.split(':')
  return {...posters[id],src}
}
function related(f){
  return [1,6,2,3,8,11,4,9,7,5].map(n=>({...posters[(f.id+n)%posters.length],src:f.src}))
}
function fmt(t){
  const s=Math.floor(t)
  return `${s>=3600?Math.floor(s/3600)+':':''}${pad(Math.floor(s/60)%60)}:${pad(s%60)}`
}
const total=f=>f.duration*60+Number(f.time.slice(-2))
const position=()=>state.positions.get(state.item)||0
function moviePage(){
  const f=selectedMovie(),saved=state.saved.has(state.item),pos=position()
  const terms=(label,values)=>`<div class="fact"><span>${label}</span><div>${values.map(v=>button('relatedTerm',label+'|'+v,v,'tag')).join('')}</div></div>`
  const back=state.history.at(-1)
  const to=back?.item?'影片详情':back?.tab==='在线收藏'?'在线收藏':back?.category||back?.tab||'在线'
  $('titlebar').innerHTML=`${button('back','',icon('back')+`<span>${escapeText(to)}</span>`,'return','aria-label="返回"')}<span class="divider">/</span><strong>影片详情</strong><div class="grow"></div>${tool('language','language','网站语言')}${tool('privacy',state.priv?'private':'eyes','隐私模糊')}`
  $('channels').innerHTML='';$('pages').innerHTML=''
  const resume=pos>1&&pos<total(f)-1
  const artwork=button('play','',`<img src="${f.image}" alt=""><span class="poster-play">${icon('play')}</span><span class="duration">${f.time}</span>${resume?`<span class="watched" style="width:${pos/total(f)*100}%"></span>`:''}`,'art feature','aria-label="播放影片"')
  const primary=button('play','',icon('play')+`<span>${resume?'继续 '+fmt(pos):'立即播放'}</span>`,'primary start')
  const heart=button('heart',state.item,icon('heart')+(saved?'已收藏':'收藏'),'secondary bookmark '+(saved?'liked filled':''),`aria-pressed="${saved}" aria-label="${saved?'取消收藏':'收藏'}"`)
  const resources=button('resources','',icon('download')+'查找资源','secondary lookup')
  const dates=`<div class="dates">${f.code}<i></i>2026-${f.date} 上架<i></i>2026-10-${pad(f.id%28+1)} 发行</div>`
  const hero=`<div class="feature-grid">${artwork}<div class="feature-info">
    <div class="overline"><b>${f.src}</b><span>${Math.floor(f.duration/60)?Math.floor(f.duration/60)+' 小时 ':''}${f.duration%60} 分钟</span></div>
    <h1>${f.name}</h1>${dates}<div class="actions">${primary}${heart}${resources}</div>
    <div class="facts">${terms('类型',f.tags.类型)}${terms('人物',f.tags.人物.slice(0,2))}${f.src==='MissAV'?terms('厂商',f.tags.厂商.slice(0,1)):terms('标签',f.tags.标签.slice(0,2))}</div>
    </div></div>`
  $('content').innerHTML=`${hero}<section class="summary"><h3>简介</h3><p>${summaries[f.art]}</p></section>
    <div class="listhead related-head">${title('相关推荐')}<span class="grow"></span><div class="arrows">${tool('prevRelated','left','向左查看推荐')}${tool('nextRelated','right','向右查看推荐')}</div></div>
    <div class="hrow more-films" id="related" tabindex="0" aria-label="相关推荐，可横向滚动">${related(f).map(card).join('')}</div>`
  const row=$('related')
  row.scrollLeft=view().x
  const update=()=>{
    view().x=row.scrollLeft
    document.querySelector('[data-do=prevRelated]').disabled=row.scrollLeft<1
    document.querySelector('[data-do=nextRelated]').disabled=row.scrollLeft+row.clientWidth>=row.scrollWidth-1
  }
  row.onscroll=update;update()
}
function begin(){
  if(state.priv){notify('请先关闭隐私模糊');return}
  remember()
  if(position()>=total(selectedMovie())-1)state.positions.delete(state.item)
  Object.assign(state,{watching:true,paused:false,full:false,hiddenRail:false})
  render()
}
function watchPage(){
  const f=selectedMovie(),saved=state.saved.has(state.item),player=$('watch')
  player.className=(state.full?'full ':'')+(state.hiddenRail?'theatre ':'')+(state.paused?'paused':'')
  player.innerHTML=`<div class="cinema-head">${tool('back','back','返回详情')}<strong>${f.name}</strong><span class="faint">${f.src}</span><div class="grow"></div>
    ${button('heart',state.item,icon('heart')+'<span>'+(saved?'已收藏':'收藏')+'</span>',`save-watch ${saved?'liked filled':''}`,`aria-label="${saved?'取消收藏':'收藏'}"`)}
    ${button('toggleRail','',icon('rail')+'<span>'+(state.hiddenRail?'显示推荐':'收起推荐')+'</span>','rail-btn',`aria-label="${state.hiddenRail?'显示推荐':'收起推荐'}"`)}</div>
    <div class="cinema-main"><section class="stage-area">
    <div id="screen" data-do="toggle" aria-label="播放画面">
      <div class="frame"><img src="${f.image}" alt="${f.name}"><canvas width="1280" height="720" id="effects"></canvas></div>
      <div class="center-play">${tool('toggle','play','继续播放')}</div>
      <div class="full-title">${tool('back','back','退出全屏')}<b>${f.name}</b></div>
      <div class="controls"><input type="range" id="timeline" min="0" max="${total(f)}" step="1" value="${Math.floor(position())}" aria-label="播放进度">
       <div class="transport">${tool('toggle',state.paused?'play':'pause',state.paused?'播放':'暂停','pp')}${tool('skipBack','behind','后退 10 秒','skip')}${tool('skipAhead','ahead','前进 10 秒','skip')}
        <div class="sound">${tool('mute',state.volume?'sound':'mute',state.volume?'静音':'取消静音')}<input id="volume" type="range" min="0" max="1" step="0.01" value="${state.volume}" aria-label="音量"></div>
        <span class="clock"><b id="elapsed">${fmt(position())}</b> <span>/ ${f.time}</span></span><div class="grow"></div>
        ${button('rate','',state.speed===1?'倍速':state.speed+'×','speed','aria-label="播放速度"')}${button('quality','',state.quality+icon('down'),'quality','aria-label="画质与来源"')}${tool('full',state.full?'shrink':'expand',state.full?'退出全屏':'全屏')}</div>
      </div>
    </div></section>
    <aside id="recommendations"><div class="row"><h3>相关推荐</h3><span class="count">10 部</span></div><div class="queue">${related(f).map(v=>button('detail',keyOf(f.src,v.id),`<div class="thumb"><img src="${v.image}" alt=""><span class="duration">${v.time}</span></div><div class="queue-name"><strong>${v.name}</strong><span>${v.code}</span><span>${v.date} 上架</span></div>`,'suggestion')).join('')}</div></aside></div>`
  const timeline=$('timeline')
  timeline.oninput=()=>seek(Number(timeline.value))
  $('volume').oninput=()=>setVolume(Number($('volume').value))
  setVolume(state.volume)
  $('screen').onpointermove=showControls
  $('screen').ondblclick=event=>{if(!event.target.closest('button,input,.controls'))toggleFull()}
  frameTime=performance.now();showControls();tick(frameTime)
}
function setVolume(v){
  state.volume=v
  const el=$('volume'),mute=el.previousElementSibling
  el.value=v;el.style.setProperty('--progress',v*100+'%')
  mute.innerHTML=icon(v?'sound':'mute');mute.title=v?'静音':'取消静音';mute.setAttribute('aria-label',mute.title)
}
function showControls(){
  clearTimeout(hideHUD)
  $('watch').classList.remove('hide-hud')
  if(state.full&&!state.paused)hideHUD=setTimeout(()=>{if($('scrim').hidden)$('watch').classList.add('hide-hud')},3200)
}
function toggleFull(){
  state.full=!state.full
  const rail=$('watch').querySelector('.queue').scrollTop
  cancelAnimationFrame(animation);fit();watchPage()
  $('watch').querySelector('.queue').scrollTop=rail
}
function togglePlay(){
  if(position()>=total(selectedMovie()))seek(0)
  state.paused=!state.paused
  const b=$('watch').querySelector('.pp')
  b.innerHTML=icon(state.paused?'play':'pause');b.title=state.paused?'播放':'暂停';b.setAttribute('aria-label',b.title)
  showControls();$('watch').classList.toggle('paused',state.paused)
}
function seek(seconds){
  state.positions.set(state.item,Math.min(total(selectedMovie()),Math.max(0,seconds)))
  showControls();updateClock()
}
function updateClock(){
  const el=$('timeline')
  el.value=position();el.style.setProperty('--progress',position()*100/Number(el.max)+'%')
  $('elapsed').textContent=fmt(position());el.setAttribute('aria-valuetext',fmt(position()))
}
function tick(now){
  if(!state.watching)return
  const f=selectedMovie(),was=Math.floor(position())
  if(!document.hidden&&!state.paused){
    const next=position()+Math.max(0,Math.min(200,now-frameTime))/1000*state.speed
    if(next>=total(f)){togglePlay();seek(total(f))}
    else state.positions.set(state.item,next)
  }
  if(was!==Math.floor(position())||now===frameTime)updateClock()
  if(!state.paused||now===frameTime)drawScene(f.art,position())
  frameTime=now;animation=requestAnimationFrame(tick)
}
// Subtle motion in the original illustrations makes transport controls testable offline.
function drawScene(art,t){
  const ctx=$('effects').getContext('2d'),tau=Math.PI*2
  ctx.setTransform(1.6,0,0,1.6,0,0);ctx.clearRect(0,0,800,450)
  if(art===0||art===6||art===11){
    for(let i=0;i<120;i++){
      const x=(i*319.37)%800,y=(art===0?314:art===6?290:352)+(i*41.8)%(art===11?93:131)
      if(art===0&&x>365+(450-y)*.45||art===6&&x<179)continue
      const shimmer=Math.pow((Math.sin(t*2+i*.7)+1)/2,5)
      ctx.fillStyle=`rgba(255,247,194,${shimmer*.95})`;ctx.fillRect(x+Math.sin(i+t)*8,y,3+shimmer*11,1.5)
    }
  }
  if(art===7||art===5||art===9||art===3){
    const snow=art===7,rain=art===5
    for(let i=0;i<130;i++){
      const y=((i*73+t*(snow?25:rain?153:art===9?-8:0))%490+490)%490-20
      if(art===3&&y>195)continue
      const x=(i*121.76+(rain?-y*.2:Math.sin(i+t*.6)*12)+800)%800
      ctx.strokeStyle=`rgba(244,250,255,${.28+.2*Math.sin(i+t*2)})`;ctx.lineWidth=1+i%3*.5;ctx.beginPath();ctx.moveTo(x,y);ctx.lineTo(x+(rain?-3:0),y+(rain?15:2));ctx.stroke()
    }
    return
  }
  for(let i=0;i<5;i++){
    const x=((t*31-i*31+1040)%1050)-65,y=68+Math.sin(t*.64+i*.6)*9+(i%2?-1:1)*i*6
    const flap=Math.sin(t*4.3-i*.84)*4.5
    ctx.strokeStyle='#203040cf';ctx.lineWidth=1.65;ctx.beginPath();ctx.moveTo(x-9,y-flap);ctx.quadraticCurveTo(x-3,y-4,x,y);ctx.quadraticCurveTo(x+4,y-4,x+9,y-flap);ctx.stroke()
  }
}
function applyFavorite(device,key,value){
  if(value)device.saved.set(key,value)
  else device.saved.delete(key)
}
function changeFavorite(key){
  const value=state.saved.has(key)?0:++ordinal
  applyFavorite(state,key,value)
  if(connected)applyFavorite(devices[1-index],key,value)
  else if(devices[0].saved.has(key)===devices[1].saved.has(key))pending.delete(key)
  else pending.set(key,value)
  if(!$('scrim').hidden)closeSheet()
  remember();render()
  const next=Array.from(document.querySelectorAll('.heart')).find(b=>b.dataset.value===key)
  if(next&&!state.item)next.focus({preventScroll:true})
  notify((value?'已加入在线收藏':'已取消收藏')+(connected?` · 已同步到${index?'电脑':'手机'}`:pending.size?' · 连接后同步':''))
}
function connection(){
  const n=pending.size
  if(!$('scrim').hidden)closeSheet()
  connected=!connected
  if(connected){
    for(const [key,value] of pending)for(const device of devices)applyFavorite(device,key,value)
    pending.clear()
  }
  remember();render()
  notify(connected?(n?`已同步 ${n} 项更改 · 两台设备的收藏一致`:'配对设备已连接'):'已模拟断开 · 仍可在本机增删收藏')
}
function turn(n){
  const v=view()
  if(n===v.page||n<1||n>(isFavorite()?Math.ceil(allItems().length/12):v.max))return
  remember()
  v.page=n
  v.y=current()?.y||0
  const restored=Boolean(current())
  render()
  if(restored)notify(`已从缓存恢复第 ${n} 页`)
}
function submitQuery(text){
  text=text.trim()
  if(!$('scrim').hidden)closeSheet()
  if(!text){if(state.query)previous();return}
  go({tab:'搜索',query:text,category:'',sort:'默认排序',duration:'不限'},true)
}
function showLanguage(lang=state.lang){
  showSheet('网站语言 · '+state.src,choices('lang',state.src==='MissAV'?['跟随应用','简体中文','繁體中文','日本語','English']:['网站默认'],state.src==='MissAV'?lang:'网站默认')+
    `<label class="check"><input id="strict" type="checkbox" ${state.strict?'checked':''}>严格匹配语言</label><p>关闭后，网站返回其他语言时也可以继续浏览。</p>`+button('applyLang',lang,'完成','primary widebtn'))
}
function activate(action,value){
  switch(action){
    case 'jump':jumpTo(Number(value));return
    case 'device':{
      if(index===Number(value))return
      const screen=state.watching?2:state.item?1:0,key=state.item
      if(state.watching)state.paused=true
      remember();index=Number(value);state=devices[index]
      if(screen&&key){
        if(state.item!==key){state.history.push(currentShell());state.item=key}
        state.full=false;state.watching=screen===2;state.paused=false
      }else if(state.watching){state.full=false;state.watching=false}
      render();return
    }
    case 'help':showSheet('试用这份设计稿',`<b>分类和滚轮</b><p>把鼠标放在快捷分类或相关推荐上滚动，手机上可以左右滑动。点网格图标打开完整目录。</p><b>分页和返回</b><p>先把第 1 页向下滚动，再翻到第 2 页。点带圆点的页码，可以回到刚才的位置。</p><b>看影片</b><p>点封面查看详情，再点播放。空格键暂停，左右方向键跳转 10 秒，F 切换全屏。Esc 逐级返回。</p><b>两台设备的在线收藏</b><p>点爱心后切换到手机，打开底部的收藏。还可以模拟断开，增删收藏后重新连接。</p><p>影片、播放、配对与网络状态均为本地演示。切换设备可以对照同一部影片的布局，播放进度各自保留。刷新预览会重置演示数据。</p>`+button('close','','开始试用','primary widebtn'));return
    case 'outside':notify('这份设计稿仅演示在线与在线收藏');return
    case 'close':closeSheet();return
    case 'online':{
      const place=state.history.findLast(p=>!p.item&&p.tab!=='在线收藏'&&p.tab!=='搜索')
      if(isFavorite()&&place)go(place,false,false);else chooseTab('发现')
      return
    }
    case 'back':previous();return
    case 'channel':if(value==='分类')go({tab:'分类',category:'',kind:'类型',query:'',dir:''});else chooseTab(value);return
    case 'favorites':if(!isFavorite()||state.item)go({tab:'在线收藏',item:'',favoriteSource:'全部',query:'',category:'',duration:'不限',sort:'默认排序'});return
    case 'favSource':go({favoriteSource:value},true,false);return
    case 'source':showSheet('切换来源',choices('site',sources,state.src));return
    case 'site':{
      closeSheet()
      if(state.src===value)return
      const tab=channels(value).includes(state.tab)?state.tab:'发现'
      go(state.returned?.[value+tab]||{...defaults,src:value,tab});return
    }
    case 'language':showLanguage();return
    case 'lang':{const old=$('strict').checked;showLanguage(value);$('strict').checked=old;return}
    case 'applyLang':{
      const strict=$('strict').checked;closeSheet()
      if(value!==state.lang||strict!==state.strict){go({lang:value,strict},true);notify('网站语言已更新，示例片名保持不变')}
      return
    }
    case 'privacy':remember();state.priv=!state.priv;render();return
    case 'refresh':{
      remember();const v=view(),y=v.y;v.entries.delete(v.page);pageEntry();if(current())current().y=y;render();notify(`已刷新第 ${v.page} 页`);return
    }
    case 'search':showSheet('搜索 · '+state.src,search('mobileFind','片名、作品代码或人物',state.query)+button('submitFind','','搜索','primary widebtn'));return
    case 'submitFind':submitQuery($('mobileFind').querySelector('input').value);return
    case 'prevRow':case 'nextRow':$('quick').scrollBy({left:(action==='prevRow'?-1:1)*$('quick').clientWidth*.8,behavior:'smooth'});return
    case 'directory':go({tab:'分类',category:'',kind:state.tab==='分类'?state.kind:'类型',query:'',dir:''});return
    case 'kind':go({kind:value,dir:''},true,false);return
    case 'clearDir':$('dirFind').reset();$('dirFind').querySelector('input').value='';state.dir='';terms();return
    case 'term':go({tab:'分类',category:value,sort:'默认排序',duration:'不限'},true);return
    case 'quick':{
      const left=$('quick').scrollLeft
      go({category:value==='全部'?'':value,kind:'类型'},true)
      $('quick').scrollLeft=left
      const el=$('quick').querySelector('.active'),row=$('quick')
      if(el.offsetLeft<row.scrollLeft||el.offsetLeft+el.offsetWidth>row.scrollLeft+row.clientWidth)row.scrollLeft=el.offsetLeft-row.clientWidth/2+el.clientWidth/2
      arrowState();return
    }
    case 'period':case 'newest':go({[action]:value},true,false);return
    case 'sort':showSheet('排序',choices('order',['默认排序','片名','时长'],state.sort,['网站顺序','本页内按名称','本页内从长到短']));return
    case 'order':closeSheet();go({sort:value},true);return
    case 'filter':showSheet('筛选',`<p>按影片时长筛选当前页，翻页时保留选择。</p>`+choices('duration',['不限','60 分钟以内','60 至 90 分钟','90 分钟以上'],state.duration)+button('applyFilter','','应用筛选','primary widebtn'));return
    case 'duration':for(const b of $('sheet').querySelectorAll('.choice')){const on=b.dataset.value===value;b.classList.toggle('checked',on);b.setAttribute('aria-pressed',on);b.querySelector('.mark').innerHTML=on?icon('check'):''}return
    case 'applyFilter':{const duration=$('sheet').querySelector('.checked').dataset.value;closeSheet();if(state.duration!==duration)go({duration},true);return}
    case 'reset':if(state.query)previous();else go({category:'',tab:'发现',duration:'不限',sort:'默认排序'},true);return
    case 'page':turn(Number(value));return
    case 'heart':changeFavorite(value);return
    case 'detail':detail(value);return
    case 'relatedTerm':{
      const [kind,category]=value.split('|')
      go({src:selectedMovie().src,tab:'分类',item:'',kind,category,dir:'',query:'',duration:'不限',sort:'默认排序'},true);return
    }
    case 'resources':showSheet('查找资源',`<p>使用作品代码在资源来源中查找。开始下载前还需选择资源并确认。</p>${search('resourceFind','搜索内容',selectedMovie().code)}<p>此预览不连接网站，也不会提交下载任务。</p>`+button('close','','返回详情','secondary widebtn'));return
    case 'prevRelated':case 'nextRelated':$('related').scrollBy({left:(action==='prevRelated'?-1:1)*$('related').clientWidth*.8,behavior:'smooth'});return
    case 'play':begin();return
    case 'full':toggleFull();return
    case 'toggle':togglePlay();return
    case 'toggleRail':state.hiddenRail=!state.hiddenRail;cancelAnimationFrame(animation);watchPage();return
    case 'skipBack':seek(position()-10);return
    case 'skipAhead':seek(position()+10);return
    case 'mute':if(state.volume)state.oldVolume=state.volume;setVolume(state.volume?0:state.oldVolume||.68);return
    case 'quality':showSheet('画质与来源',choices('pickQuality',['1080p','720p','480p'],state.quality,['来源 1','来源 1','来源 2'])+'<p>使用本地示例画面演示选择，切换时保留进度。</p>');return
    case 'pickQuality':state.quality=value;closeSheet();$('watch').querySelector('.quality').innerHTML=value+icon('down');showControls();return
    case 'rate':showSheet('播放速度',choices('pickRate',['0.75×','1×','1.25×','1.5×','2×'],state.speed+'×'));return
    case 'pickRate':state.speed=parseFloat(value);closeSheet();$('watch').querySelector('.speed').textContent=state.speed===1?'倍速':value;showControls();return
    case 'link':connection();return
    case 'sync':showFavoriteSync();return
  }
}
document.addEventListener('click',event=>{
  if(event.target===$('scrim'))return closeSheet()
  if(event.target.closest('#screen')&&!event.target.closest('button')){
    if(event.target.closest('.controls,.full-title'))return
    if($('watch').classList.contains('hide-hud'))showControls();else togglePlay()
    return
  }
  const target=event.target.closest('button[data-do]')
  if(target&&!target.disabled)activate(target.dataset.do,target.dataset.value)
})
document.addEventListener('submit',event=>{
  event.preventDefault()
  if(['find','mobileFind'].includes(event.target.id))submitQuery(event.target.querySelector('input').value)
})
document.addEventListener('input',event=>{
  if(event.target.closest('#dirFind')){state.dir=event.target.value;terms()}
})
document.addEventListener('keydown',event=>{
  if(event.key==='Escape'){
    if(!$('scrim').hidden)closeSheet()
    else if(state.watching||state.history.length)previous()
    return
  }
  if(!$('scrim').hidden)return
  if(state.watching){
    if(event.key===' '){event.preventDefault();togglePlay()}
    if(event.key.toLowerCase()==='f')toggleFull()
    if(event.key==='ArrowLeft'||event.key==='ArrowRight'){event.preventDefault();seek(position()+(event.key==='ArrowLeft'?-10:10))}
    return
  }
  if(event.target.matches('input')||state.item)return
  if((event.metaKey||event.ctrlKey)&&event.key.toLowerCase()==='k'&&!isFavorite()){
    event.preventDefault();if(index)activate('search');else $('find').querySelector('input').focus()
  }
  if(!inDirectory()&&event.altKey&&['ArrowLeft','ArrowRight'].includes(event.key)){
    event.preventDefault();turn(view().page+(event.key==='ArrowLeft'?-1:1))
  }
})
window.addEventListener('resize',()=>{fit();arrowState()})
render()
