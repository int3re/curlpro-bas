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
function action(suffix, args={}, check="true", reportName=suffix) {
  const action = manifest.actions.find(a=>a.name==="CurlPro_"+suffix);
  if (!action) throw Error(suffix);
  tested.add(action.name);
  const fields={}, params=[], values={};
  if (["Get","Post","Request"].includes(suffix)) {
    // The historical tests opt into positive matching. New 1.4 actions
    // start with all three rules disabled and "does not contain" selected.
    args={GetContent:true,GetHeaders:true,CheckResponseBody:!!args.Match,
      NotContainsBodyText:false,NotContainsCode:false,NotContainsHeadersText:false,...args};
  }
  global._=_;
  global.tr=x=>x;
  global.record=f=>{fields[f.id]=f};
  global.$=id=>({html:()=>["#back","#block_start","#block_end"].includes(id)?"":"<% record(obj) %>"});
  _.template(read(action.interface))({});
  for(const [key,f] of Object.entries(fields)){
    if(typeof f.checked==="boolean") {
      const checked = String(args[key] ?? (key === "SaveOutputs" || key === "SaveDetails" || f.checked)) === "true";
      params.push({id:key,type:"check",data:checked});
      values["in"+key]=checked;
    } else if (f.default_selector === "int") {
      const data = String(args[key] ?? f.value_number);
      params.push({id:key,type:"constr",class:"int",data});
      values["in"+key] = data;
    } else if(f.default_variable) {
      // The fixture uses explicit names both when executed and after the
      // action is reopened in BAS, regardless of new form defaults.
      const variable = "CURLPRO_" + key.toUpperCase();
      params.push({id:key,type:"var",data:variable});
      values["out"+key]="VAR_"+variable;
    } else {
      const data=String(args[key]??f.value_string);
      params.push({id:key,type:"constr",class:"string",data});
      // Keep the BAS marker editable. Expand only this fixture's Base64
      // output in the compiled expression, without interpreting source text.
      values["in"+key]=key==="FormBuilder" ?
        data.split("[[CURLPRO_RESULT]]").map(part=>JSON.stringify(part)).join(" + String(VAR_CURLPRO_RESULT) + ") :
        JSON.stringify(data);
    }
  }
  for(const k of Object.keys(args)) if(!fields[k]) throw Error(suffix+":"+k);
  const code=_.template(read(action.code[0].file))(values);
  block(code,{s:action.name,v:1,uw:"0",d:params});
  result(reportName,check.replace(/@([A-Z]+)/g,"VAR_CURLPRO_$1"));
}
result("start","true");
action("Version",{},'@VERSION === ' + JSON.stringify(manifest.major_version+"."+manifest.minor_version) + ' && @COUNT >= 416');
action("Profiles",{},"@PROFILES.length === @COUNT");
action("ClientId",{Index:"0"},"@CLIENT === 0","InitialClient");
action("Reset",{},"true","InitialReset");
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
action("SaveCookies",{ParseAsJson:false},'@SAVED === "default"');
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
action("LoadCookiesFromBrowser",{Origin:base,AllCookies:false});
action("Get",{Url:base+"/check"},'@CONTENT === "blue"');
action("Get",{Url:base+"/set"},'@CONTENT === "set"');
action("RestoreBrowserCookies",{Origin:base});
action("Reset");
action("LoadCookiesFromBrowser",{Origin:base,AllCookies:false});
action("Get",{Url:base+"/check"},'@CONTENT === "green"');

// Keep the original action IDs stable. These cases exercise 1.2 against the
// loopback server and write only the pass/fail flag, never response data.
action("ClientId",{SetClientIndex:false,Index:"9"},"@CLIENT === 1");
action("SaveCookies",{Snapshot:"bas12",ParseAsJson:true},'@SAVED.snapshot === "bas12" && @SAVED.count === 1');
action("Settings",{
  CustomPresetEnabled:true,CustomPreset:'{"Profile":"firefox-133-windows","IPVersion":"4","Timeout":10}',
  DebugMode:true,DebugToLog:true,DebugCharLimit:256
},'@SELECTEDPROFILE === "firefox-133-windows"');
action("Post",{Url:base+"/echo",BodyMode:"pairs",FormFields:"q=one two\nq=a&b=x\nflag=1"},
  '@CONTENT === "q=one+two&q=a%26b%3Dx&flag=1"');
action("Post",{Url:base+"/echo",BodyMode:"advanced",FormBuilder:'{"text":"Привет","n":7,"ok":true}',
  ContentType:"application/json",ContentAsJson:true,ContentNotEmpty:true},
  '@CONTENT.text === "Привет" && @CONTENT.n === 7 && @CONTENT.ok === true');
action("Content",{ParseJson:true},'@CONTENT.n === 7 && @CONTENT.ok === true');
action("Post",{Url:base+"/multipart",BodyMode:"advanced",ContentType:"multipart/form-data",ContentAsJson:true,
  FormBuilder:JSON.stringify([{name:"title",value:"BAS"},{name:"item",filename:"sample.bin",base64:"AQID/w=="}])},
  '@CONTENT.title === "BAS" && @CONTENT.item.filename === "sample.bin" && @CONTENT.item.base64 === "AQID/w=="');
action("Get",{Url:base+"/redirect",GetAllRedirectHeaders:true,CheckMatch:true,
  CheckResponseCode:true,InputValidCodes:"200-202, 304",Match:"default",
  CheckResponseHeaders:true,InputValidHeaders:"X-Answer: two"},
  '@STATUS === 201 && JSON.parse(@HEADERSJSON).length === 2 && JSON.parse(@HEADERSJSON)[0].status === 302 && JSON.parse(@HEADERSJSON)[1].status === 201');
action("Get",{Url:base+"/hello",CheckMatch:true,CheckResponseCode:true,NotContainsCode:true,InputValidCodes:"400-599",
  Match:"forbidden",NotContainsBodyText:true,CheckResponseHeaders:true,NotContainsHeadersText:true,InputValidHeaders:"X-Missing:"},
  '@STATUS === 201 && !@ERROR');
const bad={Url:base+"/hello",Fail:false};
action("Get",{...bad,CheckMatch:true,CheckResponseBody:false,CheckResponseCode:true,InputValidCodes:"202-299",ActionName:"Status check"},
  '@STATUS === 0 && @ERROR.indexOf("Status check") >= 0');
action("Get",{...bad,CheckMatch:true,NotContainsBodyText:true,Match:"default"},'@STATUS === 0 && !!@ERROR');
action("Get",{...bad,CheckMatch:true,CheckResponseBody:false,CheckResponseHeaders:true,InputValidHeaders:"X-Answer: three"},
  '@STATUS === 0 && !!@ERROR');
action("Get",{Url:base+"/empty",Fail:false,ContentNotEmpty:true},'@STATUS === 0 && !!@ERROR');
action("Get",{...bad,ContentLengthLimit:3},'@STATUS === 0 && !!@ERROR');
action("Get",{...bad,ContentAsJson:true},'@STATUS === 0 && !!@ERROR');
action("Get",{Url:base+"/json",ContentAsJson:true},'@CONTENT.message === "Привет" && @CONTENT.items.length === 3');
action("Get",{Url:base+"/charset",Charset:"auto"},'@CONTENT === "Кодировка"');
action("Get",{Url:base+"/retry",CheckMatch:true,CheckResponseBody:false,CheckResponseCode:true,InputValidCodes:"200",
  Rollback:false,Attempts:3,LogRetryErrors:true,EnableDelay:true,RetryDelay:10,DelayPow:true},
  '@CONTENT === "ready" && @STATUS === 200 && !@ERROR');
action("Get",{Url:base+"/rollback",CheckMatch:true,CheckResponseBody:false,CheckResponseCode:true,
  InputValidCodes:"200",Rollback:true,Fail:false},'@STATUS === 0 && !!@ERROR');
action("Get",{Url:base+"/check"},'@CONTENT === "none" && !@ERROR');

// WaitId is intentionally empty. Collect the oldest of two jobs first,
// regardless of which request the server finishes first.
action("Get",{Url:base+"/json?delay=1",ContentAsJson:true,AsyncMode:true},
  '@RESULTTHREADID > 0 && @THREADLIST.length === 1 && @THREADLIST[0] === @RESULTTHREADID');
action("Post",{Url:base+"/echo",Body:"second",AsyncMode:true},
  '@THREADLIST.length === 2 && @THREADLIST[1] === @RESULTTHREADID');
action("Get",{WaitAsync:true},
  '@CONTENT.message === "Привет" && @THREADLIST.length === 1 && @RESULTTHREADID < @THREADLIST[0]');
action("Get",{WaitAsync:true},'@CONTENT === "second" && @THREADLIST.length === 0 && !@ERROR');
action("Get",{Url:base+"/hello",ExecuteCallback:true,Code:"response.body = response.body.toUpperCase()"},
  '@CONTENT === "DEFAULT" && @STATUS === 201');
action("Crypt",{Action:"convert",Body:"fbff",InputEncoding:"hex",OutputEncoding:"base64url"},'@RESULT === "-_8"');
action("Crypt",{Action:"random-string",RandomSize:16,Alphabet:"abc"},'@RESULT.length === 16 && /^[abc]+$/.test(@RESULT)');
action("Crypt",{Action:"hkdf-sha256",Key:"test input",KeyEncoding:"utf8",Salt:"local test",Info:"BAS",KeyLength:24,
  OutputEncoding:"hex"},'@RESULT.length === 48');
action("Crypt",{Action:"pbkdf2-sha512",Key:"test input",KeyEncoding:"utf8",Salt:"local test",Iterations:2048,
  KeyLength:32,OutputEncoding:"hex"},'@RESULT.length === 64');
action("Crypt",{Action:"uuid-v4"},'@RESULT.length === 36 && @RESULT.charAt(14) === "4"');
action("WebsocketSend",{Body:"closed",WsSendFailOnError:false},'!@WSOK && !!@ERROR');
action("Reset");

// 1.3. Keep the 1.1 and 1.2 action IDs stable. These controls store the same
// source as the table editor, including repeated keys and a real BAS variable.
action("Post",{Url:base+"/echo",BodyMode:"pairs",ContentType:"application/json",ContentAsJson:true,
  FormFields:"tag=one\ntag=two\nempty=\nsign=a=b",Body:"unused"},
  '@CONTENT.tag.length === 2 && @CONTENT.tag[1] === "two" && @CONTENT.empty === "" && @CONTENT.sign === "a=b"',
  "PairsJSON");
action("Post",{Url:base+"/echo",BodyMode:"pairs",FormFields:"q=раз + &\nq=two\nempty="},
  '@CONTENT === "q=%D1%80%D0%B0%D0%B7+%2B+%26&q=two&empty="',"PairsEncoding");
action("Post",{Url:base+"/echo",BodyMode:"advanced",FormFields:"unused=1",
  FormBuilder:JSON.stringify([{name:"title",value:"one two"},{name:"title",value:"+"},{name:"empty",value:""}])},
  '@CONTENT === "title=one+two&title=%2B&empty="',"AdvancedFields");
action("Crypt",{Action:"convert",Body:"0001feff",InputEncoding:"hex",OutputEncoding:"base64"},
  '@RESULT === "AAH+/w=="',"FileBase64");
action("Post",{Url:base+"/multipart",BodyMode:"advanced",ContentType:"multipart/form-data",ContentAsJson:true,
  FormBuilder:JSON.stringify([{name:"title",value:"BAS 1.3"},
    {name:"part",filename:"example.bin",contentType:"application/octet-stream",base64:"[[CURLPRO_RESULT]]"}])},
  '@CONTENT.title === "BAS 1.3" && @CONTENT.part.filename === "example.bin" && @CONTENT.part.base64 === @RESULT',
  "MultipartVariable");
action("Post",{Url:base+"/multipart",BodyMode:"advanced",ContentType:"multipart/form-data",Fail:false,
  FormBuilder:JSON.stringify([{name:"part",filename:"example.bin",base64:"invalid*"}])},
  '@STATUS === 0 && !!@ERROR',"InvalidFileBase64");
action("Request",{Url:base+"/echo",Method:"PATCH",BodyMode:"advanced",ContentType:"application/json",
  FormBuilder:JSON.stringify([{name:"message",value:"first\nsecond"}]),ContentAsJson:true},
  '@CONTENT.message === "first\\nsecond" && !@ERROR',"RequestTable");
action("Crypt",{Action:"uuid-v3",UUIDNamespace:"dns",Body:"example.com"},
  '@RESULT === "9073926b-929f-31c2-abc9-fad77ae3e8eb"',"UUIDv3");
action("Crypt",{Action:"uuid-v5",UUIDNamespace:"url",Body:"https://example.com"},
  '@RESULT === "4fd35a71-71ef-5a55-a9d9-aa75c889a6d0"',"UUIDv5");
action("Crypt",{Action:"random-int",RandomMin:7,RandomMax:7},'@RESULT === 7',"IntegerRange");
action("Crypt",{Action:"sha3-224",Body:"abc"},
  '@RESULT === "e642824c3f8cf24ad09234ee7d3c766fc9a3a5168d0c94ad73b46fdf"',"SHA3-224");
action("Crypt",{Action:"shake128",Body:"abc",DigestLength:16},
  '@RESULT === "5881092dd818bf5cf8a3ddb793fbcba7"',"SHAKE128");
action("Crypt",{Action:"sha512-256",Body:"abc",OutputEncoding:"base64"},
  '@RESULT === "UwSOJoGUHvmbLim3a0x9q+TC0MY0/G1G4OLxMQfnryM="',"SHA512-256");
// 1.4 defaults. Keep the earlier block IDs so upgrade tests can exercise both formats.
action("ClientId", {}, "@CLIENT === 0", "InitialIndex");
action("Settings", {DebugMode:true}, '@SELECTEDPROFILE.length > 0', "DebugLimit");
action("SetHeader", {Headers:"X-Test: check14",HeadersWindowHeight:"324"}, "true", "HeaderEditor");
action("Get", {Url:base+"/hello",CheckMatch:true,CheckResponseCode:true,NotContainsCode:true,
  InputValidCodes:"400-599",CheckResponseBody:true,Match:"missing",NotContainsBodyText:true,
  CheckResponseHeaders:true,NotContainsHeadersText:true,InputValidHeaders:"X-Missing:"},
  '@STATUS === 201 && @CONTENT === "check14"', "ExcludeRules");
action("GetHeader", {Name:"X-Answer"}, '@HEADER.indexOf("one") >= 0 && @HEADER.indexOf("two") >= 0', "AllValues");
action("Proxy", {}, "true", "Direct");
action("Get", {Url:base+"/hello"}, '@STATUS === 201 && @CONTENT === "check14"', "KeepHeaders");
action("SaveCookies", {}, '@SAVED.snapshot === "default" && @SAVED.count === 0', "SnapshotMetadata");
action("WebsocketOpen", {Url:"ws://127.0.0.1:18762/ws"}, '@WSOK', "OpenFrame");
action("WebsocketSend", {Body:"text 1.4"}, '@WSOK', "TextMode");
action("WebsocketRecv", {}, '@WSOK && !@BINARY && @FRAME === "text 1.4"', "ReadFrame");
action("WebsocketClose", {}, "true", "CloseFrame");
action("WebsocketSend", {Body:"closed"}, '!@WSOK && !!@ERROR', "FrameError");
action("Get", {Url:base+"/hello",CheckMatch:true,CheckResponseBody:true,Match:"check14",
  NotContainsBodyText:true,Fail:false}, '@STATUS === 0 && !!@ERROR', "RejectMatch");
// Launch with the editor's status-only defaults. Body settings can first be
// selected when collecting the job, including for errors handled without fail().
const background = {AsyncMode:true, GetContent:false, GetHeaders:false};
const collect = {WaitAsync:true, Fail:false};
const started = '@RESULTTHREADID > 0 && @THREADLIST.length === 1 && !@ERROR';
const rejected = '@STATUS === 0 && !!@ERROR && @THREADLIST.length === 0 && @CONTENT === ""';
action("Get",{...background,Url:base+"/charset"},started,"StartCharset");
action("Get",{...collect,Charset:"auto"},'@CONTENT === "Кодировка" && @STATUS === 200 && !@ERROR',"WaitCharset");
action("Content",{Charset:"base64"},'@CONTENT === "yu7k6PDu4urg"',"ReadOriginalBytes");
action("Get",{...background,Url:base+"/hello"},started,"StartPlainText");
action("Get",{...collect,ContentAsJson:true},rejected,"RejectInvalidJsonOnWait");
action("WasError",{},"@FAILED","ReadWaitFailure");
action("Get",{...background,Url:base+"/empty"},started,"StartEmpty");
action("Get",{...collect,ContentNotEmpty:true},rejected,"RejectEmptyOnWait");
action("Get",{...background,Url:base+"/json"},started,"StartByteLimit");
action("Get",{...collect,ContentLengthLimit:1},rejected,"RejectTooLargeOnWait");
action("Get",{...background,Url:base+"/json"},started,"StartJson");
action("Post",{...collect,ContentAsJson:true},'@CONTENT.message === "Привет" && !@ERROR',"WaitJson");
action("Content",{ParseJson:true},"@CONTENT.items.length === 3","ReadJsonAgain");
action("Get",{...collect,WaitId:"900000"},'@STATUS === 0 && !!@ERROR',"UnknownJob");
action("Content",{ParseJson:true},'@CONTENT.message === "Привет"',"PreserveLastBody");
action("GetStatus",{},"@STATUS === 200","PreserveLastStatus");
// 1.6. Keep Menu and LogOnly independent of the variable-based actions above.
action("Version",{SaveOutputs:false},"true","MenuWithoutVariables");
action("Settings", {SaveOutputs:false,Profile:"chrome-158-windows",SessionProtocol:"http1",
  CacheEnabled:true,CacheMiB:4,UseKeepAlive:true,MaxIdleConns:3,IdleConnTimeout:5,
  ConnectTimeout:4,ResponseTimeout:4,IdleTimeout:5,Redirects:"false",Cookies:false,
  DisableAltSvc:true,LocalAddress:"127.0.0.1"},'@SELECTEDPROFILE.length > 0',"ClientOptions");
action("Get",{Url:base+"/redirect",InheritLimits:true},"@STATUS === 302","InheritRedirectPolicy");
action("GetStatus",{LogOnly:true},"@STATUS === 302","StatusInLog");
action("Get",{Url:base+"/set",SaveDetails:false},"@STATUS === 200","NoDetails");
action("Get",{Url:base+"/check"},'@CONTENT === "none"',"NoCookieJar");
action("Get",{Url:base+"/cached",Headers:"X-Test: original"},'@CONTENT === "original"',"CacheStore");
action("Get",{Url:base+"/cached",Headers:"X-Test: changed"},'@CONTENT === "original"',"CacheHit");
action("Get",{Url:base+"/cached",Headers:"X-Test: changed",CacheMode:"no-store"},'@CONTENT === "changed"',"CacheOverride");
action("WebsocketOpen",{Url:"ws://127.0.0.1:18762/ws?verify=1",WsHeaders:"X-Test: socket",
  Subprotocols:"echo",ConnectTimeout:3,WsDirect:true,MaxMessageSize:1},"@WSOK","SocketOptions");
action("WebsocketRecv",{},'@WSOK && @FRAME === "echo"',"SocketNegotiation");
action("WebsocketClose",{},"true","SocketDone");
action("Configure",{Profile:"random"},"true","RandomConfigure");
action("Get",{Url:base+"/hello"},'@CONTENT === "default" && @STATUS === 201',"RandomConfigureRequest");
action("Settings",{Profile:"random"},'@PROFILES.indexOf(@SELECTEDPROFILE) >= 0',"RandomSettings");
action("Get",{Url:base+"/hello?sample=1"},'@STATUS === 201',"RandomSessionFirst");
action("Get",{Url:base+"/hello?sample=2"},'@STATUS === 201',"RandomSessionSecond");
action("Settings",{Profile:"chrome-158-windows"},'@SELECTEDPROFILE === "chrome-158-windows"',"ManualAfterRandom");
// Bulk import uses the real browser of this isolated BAS test project.
action("Settings",{},"true","BrowserImportSettings");
action("Get",{Url:base+"/cookie-client"},"@STATUS === 200","ClientCookie");
action("SetHeader",{Name:"X-Test",Value:"retained"},"true","ImportKeepHeaders");
for(const host of ["127.0.0.1","localhost"]){
  const u="http://"+host+":18762/cookie-setup";
  block('load('+JSON.stringify(u)+')!',{s:"load",v:1,d:[{id:"LoadUrl",type:"constr",class:"string",data:u}]});
}
action("LoadCookiesFromBrowser",{},"true","ImportBrowserAll");
const cookieProof='@CONTENT.httpOnly && @CONTENT.empty && @CONTENT.persistent && @CONTENT.visible && @CONTENT.root && @CONTENT.secureAbsent && @CONTENT.header';
action("Get",{Url:base+"/cookie-proof",ContentAsJson:true},cookieProof+' && @CONTENT.clientOnly && !@CONTENT.scoped',"ImportedWire");
action("Get",{Url:base+"/cookie-scope/proof",ContentAsJson:true},cookieProof+' && @CONTENT.scoped',"ImportedPaths");
action("Get",{Url:"http://localhost:18762/cookie-proof",ContentAsJson:true},cookieProof+' && !@CONTENT.clientOnly',"ImportedOtherDomain");
action("LoadCookiesFromBrowser",{CookieDomain:"127.0.0.1",CookieMode:"replace"},"true","ImportReplaceFiltered");
action("Get",{Url:base+"/cookie-proof",ContentAsJson:true},cookieProof+' && !@CONTENT.clientOnly',"ReplaceWire");
action("Get",{Url:"http://localhost:18762/cookie-proof",ContentAsJson:true},'!@CONTENT.httpOnly && !@CONTENT.visible && @CONTENT.header',"FilteredDomainAbsent");
action("LoadCookiesFromBrowser",{CookieDomain:"absent.invalid"},"true","ImportEmptyMerge");
action("Get",{Url:base+"/cookie-proof",ContentAsJson:true},cookieProof,"EmptyMergeRetains");
action("LoadCookiesFromBrowser",{CookieDomain:"absent.invalid",CookieMode:"replace"},"true","ImportEmptyReplace");
action("Get",{Url:base+"/cookie-proof",ContentAsJson:true},'!@CONTENT.httpOnly && !@CONTENT.visible && @CONTENT.header',"EmptyReplaceClears");
action("LoadCookiesFromBrowser",{},"true","ReimportAll");
action("SaveCookies",{Snapshot:"browser",ParseAsJson:true},'@SAVED.count >= 12',"ImportSnapshot");
action("Reset",{},"true","ResetImported");
action("RestoreCookies",{Snapshot:"browser"},"true","RestoreImported");
action("Get",{Url:base+"/cookie-proof",ContentAsJson:true},'@CONTENT.httpOnly && @CONTENT.empty && @CONTENT.root && !@CONTENT.scoped',"ImportedSnapshotWire");
// Browser-created CHIPS with the same name/site but distinct ancestor bits.
action("Settings",{InsecureSkipVerify:true},"true","PartitionSettings");
for(const route of ["/chips-set?value=same","/chips-nested","/chips-opaque"]){
  const u=base+route;
  block('load('+JSON.stringify(u)+')!',{s:"load",v:1,d:[{id:"LoadUrl",type:"constr",class:"string",data:u}]});
}
action("LoadCookiesFromBrowser",{CookieMode:"replace"},'_cpResult.partitioned >= 3 && _cpResult.opaque >= 1',"PartitionImport");
const chips={Url:"https://127.0.0.1:18763/chips-proof",ContentAsJson:true,CookiePartitionSite:"http://127.0.0.1"};
action("Get",{...chips,CookiePartitionMode:"same-site"},'@CONTENT.same && !@CONTENT.cross && !@CONTENT.opaque',"PartitionSameSiteWire");
action("Get",{...chips,CookiePartitionMode:"cross-site"},'!@CONTENT.same && @CONTENT.cross && !@CONTENT.opaque',"PartitionAncestorWire");
action("Get",{...chips,CookiePartitionMode:"cross-site",CookiePartitionSite:"http://absent.invalid"},'!@CONTENT.same && !@CONTENT.cross && !@CONTENT.opaque',"PartitionOtherSiteAbsent");
action("SaveCookies",{Snapshot:"chips"},'@SAVED.count >= 2',"PartitionSnapshot");
action("Reset",{},"true","PartitionReset");
action("Settings",{InsecureSkipVerify:true},"true","PartitionRestoreSettings");
action("RestoreCookies",{Snapshot:"chips"},"true","PartitionRestore");
action("Get",{...chips,CookiePartitionMode:"cross-site"},'!@CONTENT.same && @CONTENT.cross',"PartitionRestoredWire");
// Record mode retains the client between runs. Clear the intentional unknown
// job error only after checking that it did not erase the previous response.
action("Reset", {}, "true", "FinalReset");
action("Get",{Url:base+"/sniffer-redirect",Headers:"Authorization: Bearer local-test\nX-API-Key: local-key",ContentAsJson:true},
  '@CONTENT.cookie.indexOf("sniffer_session=local-session") >= 0 && @CONTENT.cookie.indexOf("sniffer_empty=") >= 0 && @CONTENT.authorization === "Bearer local-test" && @CONTENT.key === "local-key"',"SnifferFullHeaders");
// 1.11. The server requires two real core retries and initiates a WS close.
action("Settings",{CoreRetries:2,RetryStatuses:"503",Backoff:10,InsecureSkipVerify:true},"true","TraceSettings");
action("Get",{Url:base+"/trace-retry",Attempts:1},'@STATUS === 200 && @CONTENT === "success on third send"',"TraceRetries");
action("Get",{Url:base+"/trace-text"},'@CONTENT.length === 140017 && @CONTENT.slice(-11) === "|Привет|end"',"TraceTextEnd");
action("Get",{Url:base+"/trace-binary",Charset:"base64"},'@CONTENT.length === 131072 && @CONTENT.slice(-8) === "QkFTMTEx"',"TraceBinaryEnd");
action("Post",{Url:base+"/echo?trace=duplex",Body:"Z".repeat(70000)+"|duplex-end",ContentType:"text/plain"},
  '@CONTENT.length === 70011 && @CONTENT.slice(-11) === "|duplex-end"',"TraceLargeUpload");
action("WebsocketOpen",{Url:"ws://127.0.0.1:18762/ws-refused"},'!@WSOK && !!@ERROR',"TraceUpgradeRejected");
action("WebsocketOpen",{Url:"wss://127.0.0.1:18763/ws-trace",Timeout:5},'@WSOK',"TraceWssOpen");
action("WebsocketRecv",{Timeout:3},'@WSOK && @FRAME === "control ready"',"TracePing");
action("WebsocketSend",{Body:"AAEC/w==",Encoding:"base64"},'@WSOK',"TraceSendBinary");
action("WebsocketRecv",{Timeout:3},'@WSOK && @BINARY && @FRAME === "AAEC/w=="',"TraceReceiveBinary");
action("WebsocketRecv",{Timeout:3},'!@WSOK && !!@ERROR',"TraceServerClose");
action("WebsocketClose",{},"true","TraceCloseIdempotent");
action("Reset",{},"true","TraceReset");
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
if (blocks.length !== id - 100 || blocks.length !== 390) throw Error("Unexpected action count");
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
    for (const field of data.d) {
      if (field.type === "var" && field.data !== "CURLPRO_" + field.id.toUpperCase())
        throw Error("Unexpected output in " + data.s + "." + field.id);
    }
    covered.add(data.s);
  }
}
if (reports !== 193 || covered.size !== manifest.actions.length) throw Error("Incomplete BAS project");
fs.writeFileSync(target,xml);
console.log(target,tested.size,"actions",blocks.length,"blocks",reports,"report rows");
