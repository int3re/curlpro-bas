// All optional controls mirror native BAS inputs. No evaluation of user code.
(function (config) {
    window.setTimeout(function () {
        var root = $("#CpForm" + config.name);
        if (!root.length || root.data("cpWorkspace")) return;
        root.data("cpWorkspace",true);
        function field(k) { return root.find("#"+k); }
        function box(k) { return root.find('[data-cp-key="'+k+'"]'); }
        function literal(k) {return root.find('[data-selector-id="'+k+'"]').text().trim()!=="expression";}
        function write(k,x) { field(k).val(x).trigger("input").trigger("change"); }
        function make(tag,cls,text) {return $("<"+tag+">").addClass(cls).text(text||"");}
        function button(host,text,fn) {
            return make("button","cp-chip",text).attr("type","button").on("click",fn).appendTo(host);
        }
        var ru=/[а-яё]/i.test(root.find(".input-group-addon,.cp-context,.toolbox-section-heading").text());
        function t(en,russian){return ru?russian:en;}
        var modes={
            patch:"Изменить",pop:"Вернуть",cancel:"Отменить",start:"Запустить",stop:"Остановить",
            status:"Состояние",wait:"Ждать",client:"Для клиента",next:"На один запрос",push:"Сохранить и применить",
            legacy:"Как раньше",custom:"Выборочно",full:"Полный",state:"Состояние",network:"Сеть",settings:"Настройки",
            cookies:"Cookies",headers:"Заголовки",response:"Ответ",error:"Ошибка",connections:"Подключения",
            list:"Список",inspect:"Параметры",select:"Выбрать",rename:"Переименовать",save:"Сохранить",load:"Загрузить",
            delete:"Удалить",all:"Все",first:"Первый",success:"Успешный",pretty:"Формат",compact:"Сжать",
            validate:"Проверить",http:"HTTP",grpc:"gRPC",stats:"Статистика",clear:"Очистить"
        };
        var buttons=[],folded=[];
        function nativeField(k,host){
            var container=make("div","cp-native");
            box(k).children().not(host).wrapAll(container);
            var item={key:k,manual:false};
            item.button=button(host,t("Manual","Вручную"),function(){item.manual=!item.manual;refresh();});
            folded.push(item);
        }
        ["ToolMode","Scope"].forEach(function(k){
            if(!field(k).length)return;
            var choices=root.find('a.variant[data-result="'+k+'"][data-variant]');
            if(!choices.length)return;
            var host=make("div","cp-bar").prependTo(box(k));
            make("small","cp-total",k==="Scope"?t("Apply","Применить"):t("Operation","Операция")).appendTo(host);
            var used={};
            choices.each(function(){
                var value=this.getAttribute("data-variant");
                if(used[value])return;used[value]=true;
                if(config.op==="reset"&&["cookies","headers","response","error","connections"].indexOf(value)>=0)return;
                var b=button(host,t(value,modes[value]||value),function(){
                    if(literal(k))write(k,value);
                });
                buttons.push({b:b,k:k,v:value});
            });
            nativeField(k,host);
        });
        var choice=root.find("[data-cp-choice]"), toggles={}, summary;
        function selections(){return (field("Selection").val()||"").split(/[,\s]+/).filter(Boolean);}
        if (choice.length){
            var nav=make("div","cp-bar").appendTo(choice);
            summary=make("small","cp-total").appendTo(nav);
            if(config.op==="reset")button(nav,t("Select all","Выбрать всё"),function(){
                if(literal("Selection"))write("Selection",Object.keys(config.labels).join(","));
            });
            button(nav,t("Clear","Снять всё"),function(){if(literal("Selection"))write("Selection","");});
            nativeField("Selection",nav);
            var group=make("div","cp-grid").appendTo(choice);
            Object.keys(config.labels).forEach(function(k){
                toggles[k]=button(group,t(k,config.labels[k]),function(){
                    if(!literal("Selection"))return;
                    var a=selections(),i=a.indexOf(k);
                    if(i>=0)a.splice(i,1);else a.push(k);
                    write("Selection",a.join(","));
                });
            });
        }
        function refresh(){
            var m=field("ToolMode").val(),o=config.op,a=selections();
            folded.forEach(function(item){
                var k=item.key;
                var known=k==="Selection"?a.every(function(x){return Object.prototype.hasOwnProperty.call(config.labels,x);}):
                    buttons.some(function(x){return x.k===k&&x.v===field(k).val();});
                var on=!known||!literal(k)||item.manual;
                box(k).children(".cp-native").toggle(on);
                item.button.attr("aria-pressed",String(on));
            });
            buttons.forEach(function(x){
                x.b.attr("aria-pressed",String(literal(x.k)&&field(x.k).val()===x.v)).prop("disabled",!literal(x.k));
            });
            function show(keys,on){keys.split(" ").forEach(function(k){box(k).toggle(on||!literal("ToolMode"));});}
            if(choice.length){
                var visible=m==="custom"||m==="patch"||!literal("ToolMode");
                choice.toggle(visible);show("Selection",visible);
                summary.text(t("Selected ","Выбрано ")+a.length);
                Object.keys(toggles).forEach(function(k){
                    var on=a.indexOf(k)!==-1;
                    toggles[k].attr("aria-pressed",String(on)).prop("disabled",!literal("Selection"));
                    if(config.groups[k])root.find('[data-cp-option-keys="'+config.groups[k]+'"]').toggle(visible&&(on||!literal("Selection")));
                });
                show("Patch Scope",m==="patch");
            }
            if(o==="manage"){show("Alias",m==="rename");show("Target",m!=="list");}
            if(o==="preset"){show("ConfigName",m!=="list");show("Scope",m==="load");}
            if(o==="jobs"){show("JobList",m!=="list");show("WaitSeconds",m!=="list"&&m!=="cancel");}
            if(o==="listen"){show("Reconnects AutoReconnect",m==="start");show("Pattern WaitSeconds",m==="wait");}
            if(o==="monitor")show("MemoryMiB MaxRows CaptureBodies",m==="start");
            if(o==="mock")show("Items",m==="http");
        }
        root.on("input change","#ToolMode,#Selection,#Scope",refresh);
        root.on("click","a.variant,[data-selector-id],.dropdown-menu a",function(){window.setTimeout(refresh,50);});
        refresh();
        if(field("QueryPairs").length){
            var q=make("div","cp-composer").prependTo(box("QueryPairs"));
            var top=make("div","cp-bar").appendTo(q);
            var rows=make("div","cp-rows").appendTo(q);
            var preview=make("code","cp-preview").appendTo(q);
            var copy;
            function draft(){
                var address=field("Url").val()||"",lines=field("QueryPairs").val()||"";
                copy.prop("disabled",true);
                if(!literal("Url")||!literal("QueryPairs")||lines.trim().charAt(0)==="{"||/\[\[|\{\{/.test(address+lines)){
                    preview.text(t("Resolved when run","Будет вычислено при выполнении"));return;
                }
                var pieces=address.split("#"),idx=pieces[0].indexOf("?");
                var base=idx<0?pieces[0]:pieces[0].slice(0,idx);
                var params=idx<0||idx===pieces[0].length-1?[]:pieces[0].slice(idx+1).split("&");
                try { lines.split(/\r?\n/).forEach(function(s){
                    if(!s.trim())return;
                    var i=s.indexOf("=");if(i<=0)throw Error();
                    var k=s.slice(0,i).trim(),v=s.slice(i+1);
                    if(!v&&field("DropEmpty").is(":checked"))return;
                    if(!k || (field("RawQuery").is(":checked")&&/[&#]/.test(k+v)))throw Error();
                    function enc(v){return field("RawQuery").is(":checked")?v:encodeURIComponent(v).replace(/%20/g,"+").replace(/[!'()*]/g,function(c){return "%"+c.charCodeAt(0).toString(16).toUpperCase();});}
                    params.push(enc(k)+"="+enc(v));
                }); } catch(e){preview.text(t("Check name=value lines","Проверьте строки имя=значение"));return;}
                if(field("SortQuery").is(":checked"))params.sort(function(a,b){
                    var x=a.split("=")[0],y=b.split("=")[0];return x<y?-1:x>y?1:0;
                });
                preview.text(base+(params.length?"?"+params.join("&"):"")+(pieces.length>1?"#"+pieces.slice(1).join("#"):""));
                copy.prop("disabled",!address);
            }
            var internal=false;
            function sync(){
                var a=[];rows.children().each(function(){
                    var inputs=$(this).find("input");if(inputs.eq(0).val())a.push(inputs.eq(0).val()+"="+inputs.eq(1).val());
                });
                internal=true;write("QueryPairs",a.join("\n"));internal=false;
            }
            function row(k,v){
                var line=make("div","cp-kv").appendTo(rows);
                [k,v].forEach(function(x,i){
                    $("<input>").attr({type:"text",placeholder:i?t("Value","Значение"):t("Key","Имя"),autocomplete:"off"})
                        .addClass("form-control input-sm").val(x).on("input",sync).appendTo(line);
                });
                button(line,"×",function(){line.remove();sync();}).attr("aria-label",t("Remove","Удалить"));
            }
            function rebuild(){
                if(internal)return;
                rows.empty();
                var data=field("QueryPairs").val()||"",lines=data.split(/\r?\n/);
                var use=literal("QueryPairs")&&lines.length<=100&&lines.every(function(s){return !s||s.indexOf("=")>0;});
                add.prop("disabled",!use);
                if(use)lines.forEach(function(s){var i=s.indexOf("=");if(i>0)row(s.slice(0,i),s.slice(i+1));});
            }
            var add=button(top,t("+ Parameter","+ Параметр"),function(){row("","");rows.children().last().find("input").first().focus();});
            copy=button(top,t("Copy URL","Копировать URL"),function(){
                if(!literal("Url")||!literal("QueryPairs"))return;
                var tmp=$("<textarea>").val(preview.text()).appendTo(q);tmp[0].select();document.execCommand("copy");tmp.remove();
            });
            field("QueryPairs").on("input change",rebuild);
            root.on("input change","#Url,#QueryPairs,#DropEmpty,#SortQuery,#RawQuery",draft);
            rebuild();draft();
            field("PreviewOnly").on("change",function(){
                if(this.checked&&!field("GetContent").is(":checked"))field("GetContent").prop("checked",true).trigger("change");
            });
        }
        ["Body","Document","Variables","Schema","Patch","Items"].forEach(function(k){
            if(!field(k).length)return;
            var host=make("div","cp-json-tools").insertBefore(field(k).closest(".input-group").length?field(k).closest(".input-group"):field(k));
            var nav=make("div","cp-bar").appendTo(host),tree=make("div","cp-json-tree").appendTo(host);
            function edit(mode){
                tree.empty();
                if(!literal(k)){tree.text(t("Expression mode","Режим выражения"));return;}
                var parsed;
                try{parsed=JSON.parse(field(k).val()||"{}");}catch(e){tree.text(t("Invalid JSON","Ошибка JSON"));return;}
                if(mode!=="tree"){write(k,JSON.stringify(parsed,null,mode==="pretty"?2:0));return;}
                function save(){write(k,JSON.stringify(parsed,null,2));}
                function render(parent,obj,depth){
                    if(depth>32){parent.text("…");return;}
                    Object.keys(obj).slice(0,200).forEach(function(key){
                        var x=obj[key],line=make("div","cp-kv").appendTo(parent);
                        if(x!==null && typeof x==="object"){
                            var d=make("details","cp-nest").appendTo(line);
                            make("summary","",key+" · "+Object.keys(x).length).appendTo(d);
                            d.on("toggle",function(){if(d.children().length===1)render(d,x,depth+1);});
                        }else{
                            make("span","",key).appendTo(line);
                            $("<input>").attr("type","text").addClass("form-control input-sm").val(JSON.stringify(x)).appendTo(line).on("change",function(){
                                try{obj[key]=JSON.parse(this.value);save();}catch(e){this.value=JSON.stringify(obj[key]);}
                            });
                        }
                        button(line,"×",function(){if(Array.isArray(obj))obj.splice(+key,1);else delete obj[key];save();edit("tree");});
                    });
                    var line=make("div","cp-kv").appendTo(parent);
                    var key=$("<input>").addClass("form-control input-sm").attr("placeholder",t("New key","Новый ключ")).appendTo(line);
                    if(Array.isArray(obj))key.hide();
                    ["null","{}","[]"].forEach(function(raw){button(line,"+ "+raw,function(){
                        if(Array.isArray(obj))obj.push(JSON.parse(raw));
                        else if(key.val()&&!Object.prototype.hasOwnProperty.call(obj,key.val()))Object.defineProperty(obj,key.val(),{value:JSON.parse(raw),writable:true,configurable:true,enumerable:true});
                        save();edit("tree");
                    });});
                }
                if(parsed && typeof parsed==="object")render(tree,parsed,0);
            }
            button(nav,t("JSON tree","Дерево JSON"),function(){if(tree.children().length)tree.empty();else edit("tree");});
            button(nav,t("Indent","С отступами"),function(){edit("pretty");});
            button(nav,t("Single line","В одну строку"),function(){edit("compact");});
            field(k).on("input",function(){if(document.activeElement===this)tree.empty();});
        });
        window.setTimeout(refresh,120);
    },0);
})
