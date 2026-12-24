using System.Text.Json;

namespace CluPanel.Desktop.Services;

public sealed class AutoLoginService
{
    public string BuildInjectionScript(string panelHost, string bindKey, string username, string password)
    {
        string origin;
        try
        {
            origin = new Uri(panelHost).GetLeftPart(UriPartial.Authority);
        }
        catch
        {
            return "";
        }
        if (string.IsNullOrWhiteSpace(origin)) return "";

        string body;
        if (!string.IsNullOrEmpty(bindKey))
        {
            body = BindJs.Replace("__BIND_KEY_JSON__", JsonSerializer.Serialize(bindKey));
        }
        else if (!string.IsNullOrEmpty(username) && !string.IsNullOrEmpty(password))
        {
            body = FillJs
                .Replace("__USER_JSON__", JsonSerializer.Serialize(username))
                .Replace("__PASS_JSON__", JsonSerializer.Serialize(password));
        }
        else
        {
            return "";
        }

        return $"(function(){{\nif (location.origin !== {JsonSerializer.Serialize(origin)}) return; if (window.__cluDesktopAutoLoginInit) return; window.__cluDesktopAutoLoginInit = 1;\n{body}\n}})();";
    }

    private const string BindJs = """
setTimeout(function(){
  var STATE = 'cluBindState';
  function st(){ try { return JSON.parse(sessionStorage.getItem(STATE) || '{"n":0,"t":0}'); } catch(e){ return {n:0,t:0}; } }
  function save(s){ try { sessionStorage.setItem(STATE, JSON.stringify(s)); } catch(e){} }
  function toast(){
    try {
      var d = document.createElement('div');
      d.textContent = '密钥自动登录中…';
      d.style.cssText = 'position:fixed;top:14px;left:50%;transform:translateX(-50%);z-index:2147483000;' +
        'padding:6px 18px;border-radius:999px;background:rgba(15,23,42,.88);color:#fff;' +
        'font:13px/26px -apple-system,system-ui,Segoe UI,Microsoft YaHei,sans-serif;';
      var host = document.body || document.documentElement;
      if (host) host.appendChild(d);
      setTimeout(function(){ try { if (d.parentNode) d.parentNode.removeChild(d); } catch(e){} }, 4000);
    } catch(e){}
  }
  fetch('/api/auth/bind/status', {credentials:'include'})
    .then(function(r){ return r.json().catch(function(){ return null; }); })
    .then(function(d){
      if (d && d.code === 0) { save({'n':0,'t':0}); return; }
      var s = st();
      if (s.n >= 3 && Date.now() - s.t < 600000) return;
      s.n++; s.t = Date.now(); save(s);
      toast();
      return fetch('/api/auth/bind/login', {
        method: 'POST',
        headers: {'Content-Type': 'application/json'},
        credentials: 'include',
        body: JSON.stringify({
          bind_key: __BIND_KEY_JSON__,
          device_name: 'CluPanel Windows 桌面端',
          device_model: 'clupanel-desktop-winui3',
          set_cookie: true
        })
      }).then(function(r){ return r.json(); }).then(function(d2){
        if (d2 && d2.code === 0 && d2.data && d2.data.token) {
          document.cookie = 'wm_session=' + d2.data.token + '; Path=/; Max-Age=2592000; SameSite=Lax';
          location.reload();
        }
      });
    }).catch(function(){});
}, 30);
""";

    private const string FillJs = """
var USER = __USER_JSON__, PASS = __PASS_JSON__, tries = 0;
function fill(el, v){
  try {
    var d = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value');
    if (d && d.set) d.set.call(el, v); else el.value = v;
    el.dispatchEvent(new Event('input', {bubbles: true}));
    el.dispatchEvent(new Event('change', {bubbles: true}));
  } catch(e){}
}
var timer = setInterval(function(){
  tries++;
  var ui = document.querySelector('input[autocomplete="username"]') ||
           document.querySelector('input[name="username"]') ||
           document.querySelector('input[type="text"]');
  var pi = document.querySelector('input[autocomplete="current-password"]') ||
           document.querySelector('input[type="password"]');
  if (ui && pi) {
    clearInterval(timer);
    fill(ui, USER);
    fill(pi, PASS);
  } else if (tries >= 40) {
    clearInterval(timer);
  }
}, 500);
""";
}
