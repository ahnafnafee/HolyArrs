package hooks

import "regexp"

// pageThemeKit goes into every plugin page's HTML, so the page wears the theme
// picked in HolyArrs from its first paint. The app sends the values (colours,
// corner radius, fonts, mode and theme name) in the frame's window.name and in
// a message on each change; the kit checks each one and only sets CSS
// variables. It reads nothing and sends nothing.
//
// With the default theme it only sets the --ha-* variables and takes the page's
// background away. Browsers paint a page that doesn't say it is dark solid
// white inside a dark app, so a page whose body text is light is marked dark
// there, apart from its fields and buttons: a white one without a text colour
// would get white text. Any other page keeps the white.
//
// Every rule sits in its own first cascade layer with zero weight, so the
// page's own CSS (layered or not) wins, HolyArrs' variable names included.
// Where a page paints a background the theme's text can't be read on, that
// element gets black or white text instead.
const pageThemeKit = `<style data-holyarrs-theme>
@layer holyarrs{
html,body{background:transparent!important}
:where(html){scrollbar-color:color-mix(in srgb,currentColor 30%,transparent) transparent}
:where(button,a,[role=tab],[role=radio],[role=button])[aria-pressed=true],:where(button,a,[role=tab],[role=radio],[role=button])[aria-selected=true],:where(button,a,[role=tab],[role=radio],[role=button])[aria-checked=true]{border-color:color-mix(in srgb,var(--ha-text,CanvasText) 35%,transparent)!important;outline-color:color-mix(in srgb,var(--ha-text,CanvasText) 35%,transparent)!important;background-color:color-mix(in srgb,var(--ha-text,CanvasText) 10%,transparent)!important;color:var(--ha-text,CanvasText)!important}
:where(html[data-ha-custom]){--bg:var(--ha-bg);--surface-1:var(--ha-surface);--surface-2:var(--ha-surface-2);--surface-3:var(--ha-surface-3);--line:var(--ha-line);--line-strong:var(--ha-line-strong);--text:var(--ha-text);--text-muted:var(--ha-text-muted);--accent:var(--ha-accent);--accent-fill:var(--ha-accent-fill);--accent-text:var(--ha-accent-text);--on-accent:var(--ha-on-accent);--ok:var(--ha-good);--wait:var(--ha-warn);--fail:var(--ha-bad);--info:var(--ha-info);--r-card:var(--ha-radius);--font-ui:var(--ha-font)}
:where(html[data-ha-custom]){background:transparent;color:var(--ha-text);font-family:var(--ha-font);accent-color:var(--ha-accent)}
:where(html[data-ha-custom][data-ha-mode=dark]){color-scheme:dark}
:where(html[data-ha-light-text]){color-scheme:only dark}
:where(html[data-ha-custom][data-ha-mode=light]),:where(html[data-ha-light-text]) :where(button,input,select,textarea){color-scheme:light}
:where(html[data-ha-custom]) :where(button,input,select,textarea){font-family:inherit}
:where(html[data-ha-custom]) :where(a){color:var(--ha-accent-text)}
}
</style><script data-holyarrs-theme>
(function(){
var root=document.documentElement,seen={};
var colour=/^(?:#[0-9a-fA-F]{3,8}|(?:rgba?\(|color\(srgb )[0-9.eE+\-%,\/ ]{1,80}\))$/;
var colours={bg:'bg',surface:'surface',surface2:'surface-2',surface3:'surface-3',line:'line',lineStrong:'line-strong',text:'text',muted:'text-muted',
accent:'accent',accentFill:'accent-fill',accentText:'accent-text',onAccent:'on-accent',good:'good',warn:'warn',bad:'bad',info:'info'};
var fixed=[],queued=false;
function rgb(s){
var m=/^(rgba?|color)\((?:srgb )?([^)]*)\)$/.exec(s);if(!m)return null;
var n=m[2].split(/[ ,\/]+/).filter(Boolean).map(Number),k=m[1]==='color'?1:255;
return{c:[n[0]/k,n[1]/k,n[2]/k],a:n.length>3?n[3]:1};
}
function light(c){var v=c.map(function(x){return x<=0.04045?x/12.92:Math.pow((x+0.055)/1.055,2.4)});return 0.2126*v[0]+0.7152*v[1]+0.0722*v[2]}
// The background painted behind el: its own, else the nearest one around it.
function under(el){for(;el;el=el.parentElement){var c=rgb(getComputedStyle(el).backgroundColor);if(c&&c.a>=0.6)return c}}
// The default theme in dark mode: is the page's own text light, on a page that doesn't say light or dark itself?
// "only" marks the kit's own color-scheme.
function lightText(){
var c=document.body&&rgb(getComputedStyle(document.body).color);
var own=!/normal|only/.test(getComputedStyle(root).colorScheme)||document.querySelector('meta[name="color-scheme"]');
root.toggleAttribute('data-ha-light-text',!!c&&!own&&root.dataset.haMode==='dark'&&!('haCustom' in root.dataset)&&light(c.c)>0.5);
}
function readable(){
queued=false;lightText();
fixed.forEach(function(f){f[0].style.color=f[1]});fixed=[];
var body=document.body;if(!body||!('haCustom' in root.dataset))return;
var probe=body.appendChild(document.createElement('a'));probe.href='#';
var link=getComputedStyle(probe).color;probe.remove();
var text=getComputedStyle(root).color,bad=[];
[body].concat([].slice.call(body.getElementsByTagName('*'),0,800)).forEach(function(el){
if(!el.style)return;
var s=getComputedStyle(el);if(s.color!==text&&s.color!==link)return;
var bg=under(el),fg=rgb(s.color);if(!bg||!fg)return;
var x=light(bg.c),y=light(fg.c);
if((Math.max(x,y)+0.05)/(Math.min(x,y)+0.05)<3)bad.push([el,x>0.18?'#111':'#fff']);
});
bad.forEach(function(b){fixed.push([b[0],b[0].style.color]);b[0].style.color=b[1]});
}
function later(){if(!queued){queued=true;setTimeout(readable,50)}}
addEventListener('DOMContentLoaded',function(){
lightText();later();
if(typeof MutationObserver==='function')new MutationObserver(function(l){
// The probe above comes and goes; only the page's own changes count.
if(l.some(function(m){return[].some.call(m.addedNodes,function(n){return n.nodeType===1&&n.isConnected&&'haCustom' in root.dataset})}))later();
}).observe(document.body,{childList:true,subtree:true});
});
addEventListener('load',later);
// A page that fades to its new text colour is looked at again once it is there.
addEventListener('transitionend',function(e){if(e.target===root||e.target===document.body)lightText()});
function set(name,value,ok){if(typeof value==='string'&&ok.test(value))root.style.setProperty(name,value);else root.style.removeProperty(name)}
function apply(t){
if(!t||typeof t!=='object'||(t.mode!=='light'&&t.mode!=='dark'))return;
var custom=t.custom===true,c=t.colors||{};
var font=/^[A-Za-z0-9 ,'"_-]{1,300}$/,size=/^[0-9]{1,3}(?:\.[0-9]{1,3})?px$/;
for(var k in colours){
set('--ha-'+colours[k],c[k],colour);
}
set('--ha-radius',t.radius,size);set('--ha-font',t.font,font);set('--ha-font-title',t.titleFont,font);
root.dataset.haMode=t.mode;
root.dataset.haTheme=typeof t.name==='string'?t.name.slice(0,60):'';
if(custom)root.dataset.haCustom='';else delete root.dataset.haCustom;
lightText();later();
}
function face(f){
if(!f||typeof FontFace!=='function'||!(f.data instanceof ArrayBuffer)||!/^[A-Za-z0-9 _-]{1,80}$/.test(f.family))return;
var key=[f.family,f.weight,f.style,f.range].join('|');if(seen[key])return;seen[key]=1;
try{var d={};if(f.weight)d.weight=f.weight;if(f.style)d.style=f.style;if(f.range)d.unicodeRange=f.range;
new FontFace(f.family,f.data,d).load().then(function(x){document.fonts.add(x)},function(){})}catch(e){}
}
try{apply(JSON.parse(window.name).holyarrsTheme)}catch(e){}
addEventListener('message',function(e){
if(e.source!==parent||!e.data)return;
if(e.data.holyarrsTheme)apply(e.data.holyarrsTheme);
if(e.data.holyarrsFont)face(e.data.holyarrsFont);
});
})();
</script>`

// Where the kit goes: the start of the head, else of the page. Only the page's
// opening is read (doctype, html, head, with comments between), so a "<head>"
// written inside a script or a comment further down is never split. Never ahead
// of the doctype, which would turn the page into quirks mode.
var kitSpot = regexp.MustCompile(`(?is)^\x{FEFF}?(?:\s|<!--.*?-->)*(?:<!doctype[^>]*>(?:\s|<!--.*?-->)*)?(?:<html(?:\s[^>]*)?>(?:\s|<!--.*?-->)*)?(?:<head(?:\s[^>]*)?>)?`)

func withThemeKit(page []byte) []byte {
	at := len(kitSpot.Find(page))
	out := make([]byte, 0, len(page)+len(pageThemeKit))
	out = append(out, page[:at]...)
	out = append(out, pageThemeKit...)
	return append(out, page[at:]...)
}
