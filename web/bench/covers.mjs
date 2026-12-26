// 首页示例用的三幅技术图解。由坐标和文字绘制，不依赖外部图片或网络字体。
import {chromium} from 'playwright'
import {mkdirSync} from 'node:fs'
const dir='tmp/covers'
mkdirSync(dir,{recursive:true})
const browser=await chromium.launch({headless:true,channel:process.env.XNS_BROWSER||'chrome'})
function canvas(ink,a,b,content){
  return '<svg xmlns="http://www.w3.org/2000/svg" width="960" height="540" viewBox="0 0 960 540" fill="none">'+
    '<defs><linearGradient id="back" x1="0" y1="0" x2="1" y2="1"><stop stop-color="'+a+'"/><stop offset="1" stop-color="'+b+'"/></linearGradient>'+
    '<pattern id="dots" width="30" height="30" patternUnits="userSpaceOnUse"><circle cx="1" cy="1" r="1.8" fill="'+ink+'" opacity=".19"/></pattern>'+
    '<filter id="sd" x="-20%" y="-20%" width="140%" height="160%"><feDropShadow dx="0" dy="9" stdDeviation="12" flood-color="#1d3848" flood-opacity=".14"/></filter></defs>'+
    '<rect width="960" height="540" fill="url(#back)"/><rect width="960" height="540" fill="url(#dots)"/>'+content+'</svg>'
}
const text=(x,y,s,size=31,color='#324a60',weight=600)=>'<text x="'+x+'" y="'+y+'" fill="'+color+'" font-size="'+size+'" font-weight="'+weight+'" font-family="Cascadia Mono, Consolas, Microsoft YaHei UI, monospace">'+s+'</text>'
const box=(x,y,w,h,r,fill)=>'<rect x="'+x+'" y="'+y+'" width="'+w+'" height="'+h+'" rx="'+r+'" fill="'+fill+'"/>'
const node=(x,y,c)=>'<circle cx="'+x+'" cy="'+y+'" r="23" stroke="'+c+'" fill="#fffcf6" stroke-width="9"/>'
const blue='#4a6d93',clay='#ab7352',jade='#436f67'
const branch=canvas(blue,'#edf2f5','#c9dbe9',
  '<path d="M96 200H818" stroke="'+blue+'" stroke-width="10" stroke-linecap="round"/>'+
  '<path d="M262 200 C353 200 317 351 431 351 H818" stroke="'+clay+'" stroke-width="10" stroke-linecap="round"/>'+
  [116,262,481,683].map(x=>node(x,200,blue)).join('')+[493,683,817].map(x=>node(x,351,clay)).join('')+
  box(604,81,156,66,24,blue)+text(643,126,'main',34,'white')+
  box(730,397,174,64,23,clay)+text(768,441,'topic',34,'white')+
  text(73,294,'共同起点',31,'#48627b')+'<path d="M209 273L246 236" stroke="#557692" stroke-width="3"/>'+
  text(68,467,'git rev-list  --left-right',31,'#37516b',500))
const shell=canvas('#5a726b','#e4efe6','#c7dad6',
  '<g filter="url(#sd)">'+box(72,62,816,415,25,'#263b44')+'</g>'+
  ['#d4a48f','#e0c890','#98bcac'].map((c,i)=>'<circle cx="'+(113+i*34)+'" cy="103" r="10" fill="'+c+'"/>').join('')+
  text(410,115,'app.log',29,'#c7d6dd',500)+
  '<path stroke="#4e626a" stroke-width="2" d="M72 144H888"/>'+
  text(116,222,'$ ',38,'#b7d7bd')+text(168,222,'grep -F',38,'#c9dfea')+text(350,222,"'a.b'",38,'#f1cd9f')+text(495,222,'app.log',38,'#e0e8e9')+
  box(114,263,84,48,6,'#43635d')+text(122,300,'a.b',36,'#f1d9b8')+
  text(116,389,'$ ',38,'#b7d7bd')+box(169,355,18,37,2,'#ccdede'))
const flow=canvas('#9f8466','#f8f1e2','#e7dcca',
  '<g filter="url(#sd)">'+box(72,119,255,115,27,'#fffdf7')+box(625,119,253,115,27,'#fffdf7')+box(338,333,296,105,26,'#f9f9f4')+'</g>'+
  text(139,188,'send()',34,jade)+text(663,188,'receiver',34,jade)+text(381,397,'ctx.Done()',34,clay)+
  '<g stroke-linecap="round" stroke-linejoin="round" stroke-width="8"><path d="M353 174H595M575 153L596 174L575 195" stroke="'+jade+'"/>'+
  '<path d="M301 259Q325 314 432 313L409 293M432 313L405 330" stroke="'+clay+'"/></g>'+
  text(394,140,'chan',31,jade,500)+text(111,390,'select',34,'#6c6559',600))
try{
  const page=await browser.newPage({viewport:{width:960,height:540},locale:'zh-CN'})
  for (const [name,picture] of Object.entries({branch,shell,flow})){
    await page.setContent('<!doctype html><meta charset="utf-8"><style>body{margin:0}svg{display:block}</style>'+picture)
    await page.evaluate(()=>document.fonts.ready)
    await page.screenshot({path:dir+'/'+name+'.png'})
  }
}finally{await browser.close()}
