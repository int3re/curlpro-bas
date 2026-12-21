// Generate a standalone native BAS project from the editor templates.
const fs = require("node:fs");
const path = require("node:path");
const _ = require(process.env.BAS_UNDERSCORE || "underscore");
const dist = path.resolve(__dirname, "../dist");
const modulePath = path.join(dist, "CurlPro");
const read = file => fs.readFileSync(path.join(modulePath, file), "utf8");
const manifest = JSON.parse(read("manifest.json"));
const base = "http://127.0.0.1:18762";
const name = process.argv[2] || "CurlPro-Integration";
if (!/^[\w-]+$/.test(name)) throw Error("Invalid test name");
const target = path.join(dist, name + ".xml");
const report = JSON.stringify(path.join(dist, name + ".jsonl").replace(/\\/g,"/"));
const tested = new Set();
const lines = ['section(1,1,1,0,function(){','section_start("Initialize", 0)!','section_end()!'];
let id=100;
function block(code, data) {
  lines.push('section_start("", ' + (++id) + ')!');
  if (!data || !data.s) throw Error("Missing editor metadata");
  lines.push("/*Dat:" + Buffer.from(JSON.stringify(data)).toString("base64") + "*/");
  lines.push(code.trim(),"section_end()!");
}
function result(label, expr) {
  // Save the editor form as well as the compiled code. Without Dat, Studio
  // displays a corrupted-action row even though the native call runs.
  const append = label !== "start";
  const value = 'JSON.stringify({name:' + JSON.stringify(label) + ',ok:!!(' + expr + ')})';
  const display = value.replace(/\bVAR_([A-Z0-9_]+)/g, "[[$1]]");
  block('native("filesystem","writefile",JSON.stringify({path:' + report +
    ',value:(' + value + ').toString()+"\\r\\n",base64:false,append:' + append + '}))',
    {s:"filesystem_writefile",v:1,uw:"0",d:[
      {id:"File",type:"constr",class:"string",data:JSON.parse(report)},
      {id:"Value",type:"constr",class:"expression",data:display},
      {id:"Check3",type:"check",data:true},
      {id:"Check",type:"check",data:append},
      {id:"Check2",type:"check",data:false}
    ]});
}
function action(suffix, args={}, check="true") {
  const action = manifest.actions.find(a=>a.name==="CurlPro_"+suffix);
  if (!action) throw Error(suffix);
  tested.add(action.name);
  const fields={}, params=[], values={};
  if (["Get","Post","Request"].includes(suffix)) args={GetContent:true,GetHeaders:true,...args};
  global._=_;
  global.tr=x=>x;
  global.record=f=>{fields[f.id]=f};
  global.$=id=>({html:()=>["#back","#block_start","#block_end"].includes(id)?"":"<% record(obj) %>"});
  _.template(read(action.interface))({});
  for(const [key,f] of Object.entries(fields)){
    if(typeof f.checked==="boolean") {
      const checked = String(args[key]??f.checked)==="true";
      params.push({id:key,type:"check",data:checked});
      values["in"+key]=checked;
    } else if (f.default_selector === "int") {
      const data = String(args[key] ?? f.value_number);
      params.push({id:key,type:"constr",class:"int",data});
      values["in"+key] = data;
    } else if(f.default_variable) {
      params.push({id:key,type:"var",data:f.default_variable});
      values["out"+key]="VAR_"+f.default_variable;
    } else {
      const data=String(args[key]??f.value_string);
      params.push({id:key,type:"constr",class:"string",data});
      values["in"+key]=JSON.stringify(data);
    }
  }
  for(const k of Object.keys(args)) if(!fields[k]) throw Error(suffix+":"+k);
  const code=_.template(read(action.code[0].file))(values);
  block(code,{s:action.name,v:1,uw:"0",d:params});
  result(suffix,check.replace(/@([A-Z]+)/g,"VAR_CURLPRO_$1"));
}
result("start","true");
action("Version",{},'@VERSION === ' + JSON.stringify(manifest.major_version+"."+manifest.minor_version) + ' && @COUNT >= 416');
action("Profiles",{},"@PROFILES.length === @COUNT");
action("ClientId",{Index:"1"},"@CLIENT === 1");
action("Configure");
action("Settings",{MaxRedirects:"4",ConnectTimeout:"5",Limit:"8"});
action("Proxy");
action("SetHeader",{Name:"X-Initial",Value:"custom"});
action("SetHeader",{Headers:"X-Test: custom\r\nX-Second: ok"});
action("Get",{Url:base+"/redirect"},'@CONTENT === "custom" && @STATUS === 201 && !@ERROR');
action("Url",{},'@FINALURL === "'+base+'/hello"');
action("Content",{},'@CONTENT === "custom"');
action("GetStatus",{},"@STATUS === 201");
action("GetHeaders",{},'@HEADERSJSON.indexOf("two") >= 0');
action("GetHeader",{Name:"x-answer",HeaderId:"1"},'@HEADER === "two"');
action("GetHeader",{Name:"X-Answer",HeaderId:"-1"},'@HEADER.indexOf("one") >= 0 && @HEADER.indexOf("two") >= 0');
action("ClearHeaders");
action("Get",{Url:base+"/hello"},'@CONTENT === "default"');
action("Post",{Url:base+"/echo",Body:"Привет BAS",CheckMatch:true,Match:"BAS"},'@CONTENT === "Привет BAS"');
action("Request",{Url:base+"/echo",Method:"PATCH",Body:"AQID/w==",Encoding:"base64"},'@CONTENT === "AQID/w=="');
action("Get",{Method:"HEAD",Url:base+"/hello",GetContent:"false",GetStatus:"false",GetHeaders:"false"},'@CONTENT === "AQID/w==" && @STATUS === 200 && !@ERROR');
action("GetStatus",{},"@STATUS === 201");
action("Post",{Method:"PUT",Url:base+"/echo",Body:"updated"},'@CONTENT === "updated" && @STATUS === 200');
action("SetError",{Text:"test message"});
action("Error",{},'@ERROR === "test message"');
action("WasError",{},"@FAILED");
action("ClientId",{Index:"0"},"@CLIENT === 0");
action("WasError",{},"!@FAILED");
action("ClientId",{Index:"1"},"@CLIENT === 1");
action("SetError",{Text:""});
action("WasError",{},"!@FAILED");
action("Get",{Url:base+"/set"},'@CONTENT === "set"');
action("SaveCookies",{},'@SAVED === "default"');
action("Reset");
action("Get",{Url:base+"/check"},'@CONTENT === "none"');
action("RestoreCookies");
action("Get",{Url:base+"/check"},'@CONTENT === "green"');
action("WebsocketOpen",{Url:"ws://127.0.0.1:18762/ws",Timeout:"5"},"@WSOK");
action("WebsocketSend",{Body:"Привет WS"},"@WSOK");
action("WebsocketRecv",{Timeout:"3"},'@WSOK && !@BINARY && @FRAME === "Привет WS"');
action("WebsocketSend",{Body:"AQID/w==",Encoding:"base64"},"@WSOK");
action("WebsocketRecv",{Timeout:"3"},'@WSOK && @BINARY && @FRAME === "AQID/w=="');
action("WebsocketClose");
action("Crypt",{Action:"sha256",Body:"abc"},'@RESULT === "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"');
action("Examples",{},'@DOCS.indexOf("curlpro-bas") > 0');
action("CheckUpdates",{},'@LATEST.indexOf("v") === 0 && !@AVAILABLE');
block('load("'+base+'/page")!',{s:"load",v:1,uw:"1",d:[{id:"LoadUrl",type:"constr",class:"string",data:base+"/page"}]});
action("LoadCookiesFromBrowser",{Origin:base});
action("Get",{Url:base+"/check"},'@CONTENT === "blue"');
action("Get",{Url:base+"/set"},'@CONTENT === "set"');
action("RestoreBrowserCookies",{Origin:base});
action("Reset");
action("LoadCookiesFromBrowser",{Origin:base});
action("Get",{Url:base+"/check"},'@CONTENT === "green"');
result("finish","true");
lines.push("})!");
if(tested.size!==manifest.actions.length) throw Error("Coverage incomplete");
const blank = process.argv[3] ? fs.readFileSync(process.argv[3],"utf8") :
  '<?xml version="1.0" encoding="UTF-8"?><BrowserAutomationStudioProject><Script></Script>' +
  '<ModuleInfo><![CDATA[{}]]></ModuleInfo><Modules/><EmbeddedData><![CDATA[[]]]></EmbeddedData>' +
  '<UnusedModules></UnusedModules><ModelList/></BrowserAutomationStudioProject>';
const xml=blank.replace(/<Script>[\s\S]*?<\/Script>/,()=>"<Script><![CDATA[\n"+lines.join("\n")+"\n]]></Script>")
    .replace(/<ModelList>[\s\S]*?<\/ModelList>/,"<ModelList/>")
    .replace(/<UnusedModules>.*?<\/UnusedModules>/,"<UnusedModules>curlImpersonate</UnusedModules>");
if(!xml.includes('section_start("Initialize"')) throw Error("Missing Script tag");
// Read the actual serialized project back as BAS would, including each
// diagnostic row. Catch missing or inconsistent metadata before publication.
const blocks = xml.split('section_start("", ').slice(1);
if (blocks.length !== id - 100) throw Error("Unexpected action count");
let reports = 0;
const covered = new Set();
for (const block of blocks) {
  const match = block.match(/^\d+\)!\n\/\*Dat:([A-Za-z0-9+/=]+)\*\//);
  if (!match) throw Error("Missing BAS action data");
  const data = JSON.parse(Buffer.from(match[1], "base64").toString("utf8"));
  if (data.s === "filesystem_writefile") {
    reports++;
    const fields = Object.fromEntries(data.d.map(f => [f.id, f]));
    if (fields.Value.class !== "expression" || fields.Value.data.includes("VAR_") ||
        fields.File.data !== JSON.parse(report) || fields.Check3.data !== true ||
        fields.Check.type !== "check" || fields.Check2.data !== false) throw Error("Invalid report form");
  } else if (data.s !== "load") {
    if (!tested.has(data.s)) throw Error("Unknown action " + data.s);
    covered.add(data.s);
  }
}
if (reports !== 54 || covered.size !== manifest.actions.length) throw Error("Incomplete BAS project");
fs.writeFileSync(target,xml);
console.log(target,tested.size,"actions");
