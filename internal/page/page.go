// Package page holds the helper that runs inside web pages, in an isolated
// JavaScript world the page cannot see or call.
package page

import _ "embed"

//go:embed page.js
var JS string

// Refill is a function that puts back databases packed by the page's "databases", before
// anything on the page runs. Opening a database queues every later request for it, so a page
// that opens the same one finds it filled. One that exists already is left alone.
const Refill = `(all=>{const l=all[location.origin];if(!l||!self.indexedDB)return;
const buf=s=>Uint8Array.from(atob(s),c=>c.charCodeAt(0)).buffer,un=v=>{if(!Array.isArray(v))return v;const[t,x,y]=v;switch(t){
case'n':return Number(x);case'u':return undefined;case'i':return BigInt(x);case'a':return x.map(un);case'd':return new Date(x);case'm':return new Map(x.map(([a,b])=>[un(a),un(b)]));
case's':return new Set(x.map(un));case'b':return buf(x);case'v':return new({DataView,Int8Array,Uint8Array,Uint8ClampedArray,Int16Array,Uint16Array,Int32Array,Uint32Array,Float32Array,Float64Array,BigInt64Array,BigUint64Array}[x])(buf(y));
case'o':{const o={};for(const[k,w]of x)Object.defineProperty(o,k,{value:un(w),enumerable:true,writable:true,configurable:true});return o}}};
for(const d of l)try{const q=indexedDB.open(d.name,d.version);q.onupgradeneeded=e=>{if(e.oldVersion)return q.transaction.abort();
for(const s of d.stores){const st=q.result.createObjectStore(s.name,{keyPath:s.path,autoIncrement:s.auto});for(const i of s.index)st.createIndex(i.name,i.path,{unique:i.unique,multiEntry:i.multi});
for(const[v,k]of s.rows)k===undefined?st.put(un(v)):st.put(un(v),un(k))}};q.onsuccess=()=>q.result.close()}catch{}})`
