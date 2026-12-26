import MarkdownIt from 'markdown-it'
import DOMPurify from 'dompurify'
import hljs from 'highlight.js/lib/core'
import bash from 'highlight.js/lib/languages/bash'
import go from 'highlight.js/lib/languages/go'
import python from 'highlight.js/lib/languages/python'
import javascript from 'highlight.js/lib/languages/javascript'
import typescript from 'highlight.js/lib/languages/typescript'
import java from 'highlight.js/lib/languages/java'
import json from 'highlight.js/lib/languages/json'
import sql from 'highlight.js/lib/languages/sql'
import yaml from 'highlight.js/lib/languages/yaml'
import xml from 'highlight.js/lib/languages/xml'
import css from 'highlight.js/lib/languages/css'
import { imagePath,safeLink } from './content'

for(const [name,lang] of Object.entries({go,bash,python,javascript,typescript,java,json,sql,yaml,xml,css}))hljs.registerLanguage(name,lang)
hljs.registerAliases(['sh','shell','console'],{languageName:'bash'})
const md=new MarkdownIt({html:false,breaks:true,linkify:false,typographer:false})
const escape=md.utils.escapeHtml
md.validateLink=url=>safeLink(url)||url.startsWith('/api/v1/posts/')
// 页面唯一的一级标题留给帖子标题。正文里的章节整体下移一级，行号锚点不变。
md.renderer.rules.heading_open=(tokens,i)=>'<h'+Math.min(6,Number(tokens[i].tag.slice(1))+1)+'>'
md.renderer.rules.heading_close=(tokens,i)=>'</h'+Math.min(6,Number(tokens[i].tag.slice(1))+1)+'>\n'
md.renderer.rules.fence=(tokens,idx)=>{
  const {info,content}=tokens[idx]
  const name=(info.trim().split(/\s+/)[0]||'').toLowerCase()
  let code=escape(content)
  if(hljs.getLanguage(name)&&content.length<50000) {
    try{code=hljs.highlight(content,{language:name,ignoreIllegals:true}).value}
    catch{/* 语法不支持时保留转义的原文 */}
  }
  return '<div class="code-card"><div class="code-top"><span>'+escape(name.slice(0,24)||'code')+
    '</span><button type="button" aria-label="复制代码" data-copy="1">复制</button></div><pre><code>'+code+'</code></pre></div>'
}
md.renderer.rules.link_open=(tokens,i)=>{
  const value=tokens[i].attrGet('href')||''
  return safeLink(value)?'<a href="'+escape(value)+'" rel="noopener noreferrer nofollow" target="_blank">':'<a>'
}
md.renderer.rules.image=(tokens,i,_opts,env)=>{
  const path=imagePath(tokens[i].attrGet('src')||'',env.postId)
  // 从不让浏览器解析用户提供的外链图片。经授权读取当前文章后才挂载 Blob。
  return path?'<img loading="lazy" data-image="'+escape(path)+'" alt="'+escape(tokens[i].content)+'">':'<span>（外部图片未加载）</span>'
}
export function renderMarkdown(source:string,postId:string,answer=false){
  return DOMPurify.sanitize(md.render(source,{postId}),{
    ALLOWED_TAGS:['a','b','blockquote','br','button','code','del','div','em','h1','h2','h3','h4','h5','h6','hr','i','img','li','ol','p','pre','s','span','strong','table','tbody','td','th','thead','tr','ul'],
    ALLOWED_ATTR:['alt','aria-label','class','data-image','data-copy','href','loading','rel','start','target','type'],
    ALLOW_DATA_ATTR:false,ALLOW_UNKNOWN_PROTOCOLS:false,
    // 对话中的链接只允许来自经过版本复查的站内引用。
    FORBID_TAGS:answer?['a','img']:[],
  })
}
