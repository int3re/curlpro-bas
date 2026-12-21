"""Compile only static, user-authored callback names and script text.

BAS applies its own asynchronous syntax to these snippets. Neither callback
names nor the JavaScript source are ever taken from an HTTP response.
"""

CALLBACKS = {"BeforeRequestFunctionName", "AfterRequestFunctionName", "RequestFunctionName",
             "GlobalBefore", "GlobalAfter", "GlobalError"}

# BAS functions use JS identifiers. Resolve names when building the action,
# never use eval or a runtime lookup of arbitrary global properties.
def reference(key):
    return ('<% var fn = JSON.parse(in' + key + ' || \'""\'); '
            'if(fn && !/^[a-zA-Z_А-Яа-яЁё][a-zA-Z_А-Яа-яЁё0-9]*$/.test(fn)) '
            'throw Error("Invalid BAS function name"); %><%= fn || "null" %>')


def configure():
    # Keep global choices per client and BAS execution context.
    return [
        'if(typeof _curlproCallbacks === "undefined"){_curlproCallbacks = {};}',
        '_curlproCallbacks[_cpResult.index] = [' + ", ".join(
            reference(k) for k in ("GlobalBefore", "GlobalAfter", "GlobalError")) + '];',
    ]


def before():
    return [
        'var _cpHandlers = [' + ", ".join(reference(k) for k in (
            "BeforeRequestFunctionName", "AfterRequestFunctionName", "RequestFunctionName")) + '];',
        'if (<%= inUseGlobalCallbacks %> && typeof _curlproCallbacks !== "undefined") {',
        '  var _cpSlot = JSON.parse(native("curlprobas","sync_call",\'{"op":"client"}\')).index;',
        '  var _cpGlobal = _curlproCallbacks[_cpSlot] || [];',
        '  for(var _cpI=0; _cpI<3; _cpI++){_cpHandlers[_cpI] = _cpHandlers[_cpI] || _cpGlobal[_cpI];}',
        '}',
        '_if(!<%= inWaitAsync %> && !!_cpHandlers[0], function(){',
        '  _call_function(_cpHandlers[0], {method:String(<%= inMethod %>),url:String(<%= inUrl %>)})!',
        '  _result_function();',
        '})!',
    ]


def after():
    return [
        'if(_cpResult.debug){log(_cpResult.debug);}',
        'if(_cpResult.retrylog){for(var _cpN=0;_cpN<_cpResult.retrylog.length;_cpN++)'
        '{log(_cpResult.retrylog[_cpN]);}}',
        'if(<%= inAsyncMode %> && <%= inLogAddThreadSuccess %> && _cpResult.pending)'
        '{log("CurlPro #" + _cpResult.job);}',
        'if(<%= inAsyncMode %> && <%= inLogAddThreadError %> && !_cpResult.ok)'
        '{log("CurlPro: background request failed");}',
        '<% if(inExecuteCallback){ %>',
        'if(!_cpResult.pending){(function(response){',
        '<%= JSON.parse(inCode) %>',
        '})(_cpResult);}',
        '<% } %>',
    ]


def finish():
    return [
        'var _cpHandler = _cpHandlers[_cpResult.ok ? 1 : 2];',
        '_if(!!_cpHandler && !_cpResult.pending, function(){',
        '  _call_function(_cpHandler, {status:_cpResult.status || 0, body:_cpResult.body || "",'
        ' headers:_cpResult.headers || {}, error:_cpResult.error || ""})!',
        '  _result_function();',
        '})!',
    ]
