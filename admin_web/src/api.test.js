import {test} from 'node:test';
import assert from 'node:assert/strict';
globalThis.localStorage={removeItem(){}};
globalThis.window={location:{pathname:'/'},dispatchEvent(){}};
Object.defineProperty(globalThis,'navigator',{value:{userAgent:'test'},configurable:true});
const {api,getToken}=await import('./api.js');
const session=(name)=>({token:name,sessionId:name,user:{id:name}});
const response=(data,status=200)=>new Response(JSON.stringify(data),{status,headers:{'Content-Type':'application/json'}});
let handler;
globalThis.fetch=(url,options)=>handler(url,options);
test('old protected request cannot retry under a different account',async()=>{
 let finish;
 handler=async(url)=>url.endsWith('/auth/login')?response(session('A')):new Promise(resolve=>{finish=resolve;});
 await api.login('a@test.invalid','password');
 const pending=api.getDevices();
 handler=async()=>response(session('B'));
 await api.login('b@test.invalid','password');
 finish(response({},401));
 await assert.rejects(pending,/Session changed/);
 assert.equal(getToken(),'B');
});
test('old refresh cannot expire or overwrite a newly signed-in account',async()=>{
 let finish;
 handler=async(url)=>url.endsWith('/auth/login')?response(session('C')):new Promise(resolve=>{finish=resolve;});
 await api.login('c@test.invalid','password');
 const pending=api.bootstrap();
 handler=async()=>response(session('D'));
 await api.login('d@test.invalid','password');
 finish(response(session('C-old')));
 assert.equal(await pending,null);
 assert.equal(getToken(),'D');
});

test('refresh cannot silently replace the account with a different cookie session',async()=>{
 handler=async()=>response(session('E'));
 await api.login('e@test.invalid','password');
 handler=async()=>response(session('F'));
 assert.equal(await api.bootstrap(),null);
 assert.equal(getToken(),'E');
});
