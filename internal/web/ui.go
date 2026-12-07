package web

// indexHTML is the single-page control UI: set custom DNS, add/remove/toggle rules.
// No external assets — works fully offline on 127.0.0.1.
var indexHTML = []byte(`<!doctype html>
<html lang="fa" dir="rtl">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>DNS Router</title>
<link rel="icon" type="image/svg+xml" href="/logo.svg">
<style>
  :root{
    --bg:#0A0B0D; --bg2:#0E1012; --panel:#121316; --panel2:#1B1D21;
    --line:#24272C; --line2:#2E3138;
    --text:#F4F2EC; --muted:#8F939B; --faint:#5E636D;
    --accent:#C6F432; --bad:#FF6B6B; --warn:#FFB35C;
    color-scheme:dark;
  }
  *{box-sizing:border-box}
  [hidden]{display:none!important}
  html{scrollbar-color:var(--line2) var(--bg)}
  body{margin:0;min-height:100vh;background-color:var(--bg);background-image:radial-gradient(#1A1C20 1.2px,transparent 1.2px);background-size:26px 26px;color:var(--text);font-family:'Vazirmatn','Segoe UI',Tahoma,system-ui,sans-serif;direction:rtl;font-size:15px;line-height:1.6}
  button{font-family:inherit}
  .ico{width:20px;height:20px;stroke:currentColor;fill:none;stroke-width:1.8;stroke-linecap:round;stroke-linejoin:round;flex-shrink:0}

  .wrap{max-width:1160px;margin:0 auto;padding:28px 40px 40px;display:flex;flex-direction:column;gap:28px}

  /* ---------- header ---------- */
  .topbar{display:flex;align-items:center;justify-content:space-between}
  .brand{display:flex;align-items:center;gap:12px;color:var(--text);font-weight:700;font-size:18px}
  .brand .logo{width:36px;height:36px;flex-shrink:0;display:grid;place-items:center;border-radius:11px;background:var(--accent);color:#0A0B0D}
  .brand .logo img{width:100%;height:100%;display:block;border-radius:inherit}
  .iconbtn{width:40px;height:40px;border:0;border-radius:12px;background:transparent;color:var(--muted);display:grid;place-items:center;cursor:pointer}
  .iconbtn:hover{background:var(--line);color:var(--text)}

  /* ---------- hero ---------- */
  .hero{display:flex;flex-direction:column;gap:10px}
  .hero h1{margin:0;font-size:40px;line-height:1.35;font-weight:800;letter-spacing:-.01em}
  .hero h1 span{color:var(--accent)}
  .hero p{margin:0;color:var(--muted);font-size:16px}

  /* ---------- toolbar ---------- */
  .toolbar{display:flex;align-items:center;justify-content:space-between;gap:12px}
  .filters{display:flex;align-items:center;gap:12px;flex-wrap:wrap;min-width:0}
  .tabs{display:flex;gap:2px;padding:4px;background:var(--panel);border:1px solid var(--line);border-radius:13px}
  .tab{border:0;border-radius:9px;padding:8px 18px;background:transparent;color:var(--muted);font:inherit;font-size:14px;cursor:pointer}
  .tab[aria-pressed="true"]{background:var(--line);color:var(--text)}
  .tab:hover{color:var(--text)}
  .add{display:flex;align-items:center;gap:8px;height:44px;padding:0 22px;border:0;border-radius:13px;background:var(--accent);color:#0A0B0D;font:inherit;font-weight:700;font-size:15px;cursor:pointer;white-space:nowrap;box-shadow:0 14px 36px -18px rgba(198,244,50,.55)}
  .add:hover{filter:brightness(1.04)}
  .add:active{transform:translateY(1px)}
  .add .ico{width:18px;height:18px;stroke-width:2.4}

  /* ---------- board ---------- */
  .board{display:flex;align-items:stretch;padding:28px;min-height:526px;background:rgba(18,19,22,.7);border:1px solid var(--line);border-radius:32px}
  .rules-col{flex:0 0 400px;display:flex;flex-direction:column;min-width:0;min-height:468px;max-height:468px}
  .routes,.apps,.sheet{scrollbar-width:thin;scrollbar-color:transparent transparent}
  .routes.is-scrolling,.apps.is-scrolling,.sheet.is-scrolling{scrollbar-color:rgba(244,242,236,.18) transparent}
  .routes::-webkit-scrollbar,.apps::-webkit-scrollbar,.sheet::-webkit-scrollbar{width:6px;height:6px}
  .routes::-webkit-scrollbar-button,.apps::-webkit-scrollbar-button,.sheet::-webkit-scrollbar-button{display:none}
  .routes::-webkit-scrollbar-track,.apps::-webkit-scrollbar-track,.sheet::-webkit-scrollbar-track{background:transparent}
  .routes::-webkit-scrollbar-thumb,.apps::-webkit-scrollbar-thumb,.sheet::-webkit-scrollbar-thumb{background:transparent;border-radius:999px}
  .routes.is-scrolling::-webkit-scrollbar-thumb,.apps.is-scrolling::-webkit-scrollbar-thumb,.sheet.is-scrolling::-webkit-scrollbar-thumb{background:rgba(244,242,236,.18)}
  .routes{list-style:none;margin:0;padding:0 4px 0 0;display:flex;flex-direction:column;gap:12px;min-height:0;overflow-y:auto;overscroll-behavior:contain}

  .route{position:relative;display:flex;align-items:center;gap:14px;height:68px;flex-shrink:0;padding:0 18px;background:var(--panel);border:1px solid var(--line);border-radius:18px;transition:border-color .15s,box-shadow .15s,background .15s}
  .route.to-custom{border-color:rgba(198,244,50,.5);box-shadow:0 0 28px rgba(198,244,50,.08)}
  .route .av{width:40px;height:40px;flex-shrink:0;display:grid;place-items:center;border:1px solid #2C2F35;border-radius:12px;background:var(--panel2);color:var(--muted);font:700 16px/1 Inter,system-ui,sans-serif}
  .route.to-custom .av{color:var(--accent);border-color:rgba(198,244,50,.45)}
  .rtext{flex:1;min-width:0;padding-inline-end:34px}
  .rname{font-weight:500;font-size:16px;line-height:1.5;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
  .rmeta{margin-top:2px;color:var(--muted);font-size:13px;line-height:1.5;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}

  .sw{position:relative;width:48px;height:28px;flex-shrink:0;padding:0;border:0;border-radius:14px;background:#5E636D;cursor:pointer;transition:background .16s}
  .sw::after{content:"";position:absolute;top:3px;right:3px;width:22px;height:22px;border-radius:50%;background:#F4F2EC;transition:transform .16s,background .16s}
  .sw[aria-checked="true"]{background:var(--accent)}
  .sw[aria-checked="true"]::after{transform:translateX(-20px);background:#0A0B0D}

  .del{position:absolute;left:72px;top:50%;transform:translateY(-50%);width:28px;height:28px;display:grid;place-items:center;border:0;border-radius:8px;background:transparent;color:var(--muted);cursor:pointer;opacity:0;pointer-events:none;transition:opacity .15s,color .15s,background .15s}
  .route:hover .del,.route:focus-within .del{opacity:.65;pointer-events:auto}
  .del:hover,.del:focus-visible{opacity:1;color:var(--bad);background:rgba(255,107,107,.1)}
  @media (hover:none){.del{opacity:.55;pointer-events:auto}}

  .wires{position:relative;flex:1 1 120px;min-width:120px}
  .wires svg{position:absolute;inset:0;width:100%;height:100%;overflow:visible}
  @keyframes flow{to{stroke-dashoffset:-28}}
  @keyframes flowSys{to{stroke-dashoffset:-24}}
  .wires .fl{stroke-dasharray:6 8;animation:flow 1.1s linear infinite}
  .wires .fo{stroke-dasharray:5 7;opacity:.8;animation:flowSys 1.65s linear infinite}

  .dns-col{flex:0 0 300px;display:flex;flex-direction:column;justify-content:space-between;gap:12px;min-height:468px}

  .lime{height:290px;background:var(--accent);color:#0A0B0D;border-radius:26px;padding:22px 22px 20px;display:flex;flex-direction:column;justify-content:space-between;box-shadow:0 0 90px rgba(198,244,50,.22)}
  .lime.off{box-shadow:none}
  .lime-head{display:flex;align-items:center;justify-content:space-between;gap:8px}
  .lime-head b{font-size:16px;font-weight:700;white-space:nowrap}
  .addr-pill{display:flex;align-items:center;gap:4px;min-width:0;padding:3px 3px 3px 10px;background:rgba(10,11,13,.12);border-radius:999px}
  .addr-pill:hover{background:rgba(10,11,13,.2)}
  .addr{min-width:0;max-width:132px;height:28px;padding:0 2px;border:0;background:transparent;overflow:hidden;text-overflow:ellipsis;white-space:nowrap;direction:ltr;text-align:left;font:12px/1.6 ui-monospace,Menlo,monospace;color:#0A0B0D;cursor:pointer}
  .copy{width:28px;height:28px;flex-shrink:0;display:grid;place-items:center;border:0;border-radius:50%;background:transparent;color:#0A0B0D;cursor:pointer}
  .copy:hover{background:rgba(10,11,13,.12)}
  .lime-main{display:flex;align-items:center;gap:16px}
  .power{width:76px;height:76px;flex-shrink:0;display:grid;place-items:center;border:0;border-radius:50%;background:#0A0B0D;cursor:pointer}
  .power svg{width:32px;height:32px;fill:none;stroke:var(--accent);stroke-width:2.2;stroke-linecap:round;stroke-linejoin:round}
  .lime.off .power svg{stroke:#6B7060}
  .lime-state .state{font-size:30px;font-weight:800;line-height:1.2}
  .lime-state .count{margin-top:2px;color:#1E2600;font-size:14px}
  .lime-note{margin:0;color:#1E2600;font-size:13px;line-height:1.8}

  .sys{height:138px;background:var(--panel);border:1px solid var(--line);border-radius:26px;padding:22px;display:flex;flex-direction:column;justify-content:center;gap:6px}
  .sys b{font-size:16px;font-weight:700}
  .sys-note{color:var(--muted);font-size:13px;line-height:1.8}

  .empty-state{flex:1;display:flex;flex-direction:column;align-items:center;justify-content:center;gap:7px;padding:34px 20px;border:1px dashed var(--line2);border-radius:18px;text-align:center}
  .empty-state .eicon{width:46px;height:46px;display:grid;place-items:center;border:1px solid var(--line2);border-radius:14px;background:var(--panel2);color:var(--muted);margin-bottom:2px}
  .empty-state .eicon svg{width:21px;height:21px;stroke:currentColor;fill:none;stroke-width:1.7;stroke-linecap:round;stroke-linejoin:round}
  .empty-state b{font-size:14.5px}
  .empty-state p{margin:0;max-width:44ch;color:var(--muted);font-size:12.5px;line-height:1.9}
  .empty-state button{margin-top:5px;height:38px;padding:0 15px;border:1px solid rgba(198,244,50,.35);border-radius:11px;background:rgba(198,244,50,.06);color:var(--accent);font:inherit;font-size:12.5px;font-weight:700;cursor:pointer}
  .empty-state button:hover{background:rgba(198,244,50,.1)}

  /* ---------- usage (full-width strip under the board) ---------- */
  .usage{display:flex;flex-wrap:wrap;align-items:center;gap:12px 20px;padding:14px 18px;border:1px solid var(--line);border-radius:22px;background:rgba(18,19,22,.7)}
  .usage[hidden]{display:none}
  .usage-top{display:flex;align-items:center;gap:13px;min-width:0}
  .ring{position:relative;width:64px;height:64px;flex-shrink:0;border-radius:50%;background:conic-gradient(var(--accent) calc(var(--p,0)*1%),var(--line) 0);display:grid;place-items:center}
  .ring::before{content:"";position:absolute;inset:6px;border-radius:50%;background:var(--panel)}
  .ring-in{position:relative;text-align:center}
  .ring-in b{display:block;font-size:13px;font-weight:800;line-height:1.25;font-variant-numeric:tabular-nums}
  .ring-in span{display:block;color:var(--muted);font-size:8.5px}
  .usage-title{min-width:0}
  .usage h2{margin:0;font-size:14px;font-weight:800;line-height:1.5}
  .usage-sub{margin:1px 0 0;color:var(--muted);font-size:10.5px;line-height:1.6}
  .usage-big{display:flex;align-items:baseline;gap:5px;flex-wrap:wrap;white-space:nowrap}
  .usage-big b{color:var(--accent);font-size:17px;font-weight:800;line-height:1.3;font-variant-numeric:tabular-nums}
  .usage-big span{color:var(--muted);font-size:10.5px}
  .ustats{display:flex;gap:6px;margin-inline-start:auto}
  .ustat{min-width:108px;padding:7px 11px;border:1px solid var(--line);border-radius:11px;background:var(--bg2)}
  .ustat span{display:block;color:var(--muted);font-size:10px;line-height:1.6}
  .ustat b{display:block;overflow:hidden;text-overflow:ellipsis;white-space:nowrap;font-size:12.5px;font-weight:700;line-height:1.6;font-variant-numeric:tabular-nums}
  .usage #xuMsg{flex:1 1 100%;margin:0}
  .hint{margin:0;color:var(--muted);font-size:12px;line-height:1.8}

  /* ---------- settings ---------- */
  .set-block{display:flex;flex-direction:column;gap:7px}
  .set-label{font-size:12.5px;font-weight:700;color:var(--text)}
  .dns-form{display:flex;gap:6px}
  .dns-form input{flex:1;min-width:0;height:42px;padding:0 11px;border:1px solid var(--line2);border-radius:10px;background:var(--bg2);color:var(--text);font:12.5px/1 ui-monospace,Menlo,monospace;outline:none}
  .dns-form input:focus{border-color:rgba(198,244,50,.45);box-shadow:0 0 0 3px rgba(198,244,50,.08)}
  .dns-form button{height:42px;padding:0 14px;border:0;border-radius:10px;background:var(--accent);color:#0A0D0E;font-size:13px;font-weight:800;cursor:pointer}
  .seg{display:inline-flex;gap:2px;padding:3px;border:1px solid var(--line);border-radius:12px;background:var(--bg2)}
  .set-block .seg{align-self:flex-start}
  .seg button{border:0;border-radius:9px;background:transparent;color:var(--muted);font-size:12.5px;padding:6px 13px;cursor:pointer}
  .seg button[aria-pressed="true"]{background:var(--line);color:var(--text)}
  .seg button:hover{color:var(--text)}

  /* ---------- add dialog ---------- */
  .modal{position:fixed;inset:0;z-index:50;display:grid;place-items:center;padding:20px;background:rgba(5,7,8,.72);backdrop-filter:blur(7px);animation:fade .16s ease}
  @keyframes fade{from{opacity:0}to{opacity:1}}
  .sheet{width:min(560px,100%);max-height:min(760px,94vh);overflow:auto;display:flex;flex-direction:column;gap:16px;padding:22px;border:1px solid var(--line2);border-radius:24px;background:linear-gradient(180deg,#15171A,#101214);box-shadow:0 34px 100px rgba(0,0,0,.6);animation:rise .18s ease}
  @keyframes rise{from{opacity:0;transform:translateY(10px)}to{opacity:1;transform:none}}
  .sheet-head{display:flex;align-items:flex-start;justify-content:space-between;gap:12px}
  .sheet-head h2{margin:0;font-size:19px;font-weight:800}
  .sheet-head p{margin:3px 0 0;color:var(--muted);font-size:12.5px;line-height:1.8}
  .ib{width:36px;height:36px;display:grid;place-items:center;border:0;border-radius:10px;background:transparent;color:var(--muted);cursor:pointer}
  .ib:hover{background:var(--panel2);color:var(--text)}
  .kinds{display:grid;grid-template-columns:1fr 1fr;gap:10px}
  .kind{display:flex;flex-direction:column;gap:2px;padding:12px 14px;border:1px solid var(--line2);border-radius:14px;background:var(--bg2);color:var(--text);font:inherit;text-align:start;cursor:pointer;transition:border-color .15s,background .15s}
  .kind svg{width:20px;height:20px;margin-bottom:5px;color:var(--muted)}
  .kind b{font-size:14.5px}
  .kind span{color:var(--muted);font-size:11.5px;line-height:1.7}
  .kind[aria-selected="true"]{border-color:rgba(198,244,50,.5);background:rgba(198,244,50,.055)}
  .kind[aria-selected="true"] svg{color:var(--accent)}
  .field{display:flex;align-items:center;gap:10px;height:50px;padding:0 15px;border:1px solid var(--line2);border-radius:13px;background:var(--bg2)}
  .field:focus-within{border-color:rgba(198,244,50,.5);box-shadow:0 0 0 3px rgba(198,244,50,.08)}
  .field svg{width:18px;height:18px;color:var(--muted);flex-shrink:0}
  .field input{flex:1;min-width:0;border:0;background:transparent;color:var(--text);font:inherit;font-size:15px;outline:none}
  .field input::placeholder{color:var(--faint)}
  .field #rvalue{direction:ltr;text-align:left;font:14px/1.4 ui-monospace,Menlo,monospace}
  .pane{display:flex;flex-direction:column;gap:10px}
  .prev{margin:0;min-height:21px;color:var(--muted);font-size:12.5px;line-height:1.8}
  .prev b{display:inline-block;color:var(--accent);font:600 12.5px/1.4 ui-monospace,Menlo,monospace;direction:ltr}
  .prev.bad{color:var(--bad)}
  .primary{width:100%;height:46px;border:0;border-radius:12px;background:var(--accent);color:#0A0D0E;font:inherit;font-size:14px;font-weight:800;cursor:pointer}
  .primary:hover{filter:brightness(1.04)}
  .primary:disabled{opacity:.32;cursor:not-allowed;filter:none}
  .app-meta{display:flex;align-items:center;justify-content:space-between;gap:12px;color:var(--muted);font-size:11px}
  .apps{list-style:none;margin:0;padding:2px;max-height:min(56vh,440px);overflow-y:auto;display:flex;flex-direction:column;gap:3px}
  .approw{display:flex;align-items:center;gap:11px;width:100%;padding:7px 9px;border:1px solid transparent;border-radius:11px;background:transparent;color:var(--text);font:inherit;cursor:pointer;text-align:start}
  .approw:hover,.approw:focus-visible{background:var(--panel2);border-color:var(--line2)}
  .approw .av{position:relative;width:30px;height:30px;font-size:12px;border-radius:8px}
  .approw .av img{position:absolute;inset:2px;width:calc(100% - 4px);height:calc(100% - 4px);object-fit:contain;border-radius:6px;background:var(--bg2)}
  .approw .av.hasimg{color:transparent;background:var(--panel2);border-color:var(--line)}
  .approw .av .live{position:absolute;z-index:1;bottom:-2px;inset-inline-start:-2px;width:8px;height:8px;border:2px solid var(--bg2);border-radius:50%;background:var(--accent)}
  .approw .tx{flex:1;min-width:0;display:flex;flex-direction:column;gap:1px;text-align:start}
  .approw .nm{overflow:hidden;text-overflow:ellipsis;white-space:nowrap;font-size:13px;font-weight:600}
  .approw .sub{overflow:hidden;text-overflow:ellipsis;white-space:nowrap;font-size:10.5px;color:var(--muted);direction:ltr;text-align:right}
  .apps .grp{position:sticky;top:0;z-index:2;display:flex;align-items:center;justify-content:flex-start;gap:6px;padding:8px 10px 5px;border-bottom:1px solid var(--line);background:rgba(16,18,20,.95);backdrop-filter:blur(4px);color:var(--muted);font-size:10.5px;font-weight:600}
  .apps .grp .n{color:var(--faint);font-variant-numeric:tabular-nums}
  .approw .go{padding:4px 9px;border:1px solid var(--line);border-radius:999px;color:var(--muted);font-size:10.5px;line-height:1.5;white-space:nowrap}
  .approw:hover .go{color:var(--accent);border-color:rgba(198,244,50,.35)}
  .approw.off .go{color:var(--accent);border-color:rgba(198,244,50,.4);background:rgba(198,244,50,.06)}
  .approw[disabled]{cursor:default;opacity:.5}
  .approw[disabled] .go,.approw[disabled]:hover .go{color:var(--accent);border-color:transparent;padding-inline:0}
  .approw[disabled]:hover{background:transparent;border-color:transparent}
  .av{width:32px;height:32px;display:grid;place-items:center;border:1px solid var(--line2);border-radius:9px;background:var(--panel2);color:var(--muted);font:700 13px/1 system-ui,sans-serif;flex-shrink:0}
  .empty{margin:0;padding:6px 2px;color:var(--muted);font-size:12px;line-height:1.8}

  #status{position:fixed;z-index:80;inset-inline:0;bottom:22px;margin:0 auto;width:max-content;max-width:90vw;padding:10px 18px;border:1px solid var(--line);border-radius:12px;background:var(--panel2);font-size:13px;opacity:0;transform:translateY(8px);transition:opacity .18s,transform .18s;pointer-events:none}
  #status.show{opacity:1;transform:none}
  #status.ok{color:var(--accent);border-color:rgba(198,244,50,.35)}
  #status.bad{color:var(--bad);border-color:rgba(255,107,107,.35)}

  :focus-visible{outline:2px solid rgba(198,244,50,.6);outline-offset:2px}

  @media (max-width:980px){
    .board{flex-direction:column;padding:20px;gap:16px;min-height:0}
    .rules-col{flex:1 1 auto;min-height:0}
    .wires{display:none}
    .dns-col{flex:none;min-height:0;order:-1}
    .lime{height:auto;gap:18px}
    .sys{height:auto}
  }
  @media (max-width:720px){
    .wrap{padding:18px 16px 32px;gap:22px}
    .usage{padding:14px;border-radius:18px;gap:12px}
    .usage .ustats{display:grid;grid-template-columns:1fr 1fr;width:100%;margin:0}
    .usage .ustat.wide{grid-column:1/-1}
    .hero h1{font-size:28px}
    .toolbar{flex-direction:column-reverse;align-items:stretch;gap:10px}
    .filters{flex-direction:column;align-items:stretch;gap:10px}
    .filters .seg{align-self:center}
    .tabs{justify-content:center}
    .add{justify-content:center;width:100%}
    .board{padding:14px;border-radius:24px}
    .route{height:auto;min-height:64px;padding:9px 12px;gap:10px}
    .rtext{padding-inline-end:0}
  }
  @media (max-width:600px){
    .route{display:grid;grid-template-columns:auto minmax(0,1fr) auto;grid-template-rows:auto auto;gap:3px 10px}
    .route .av{grid-area:1/1/3/2}
    .rtext{grid-area:1/2/2/3}
    .sw{grid-area:1/3/2/4;justify-self:center}
    .del{position:static;grid-area:2/3/3/4;transform:none;justify-self:center;width:24px;height:24px;opacity:.55;pointer-events:auto}
    .lime{padding:18px}
    .lime-main{gap:12px}
    .power{width:64px;height:64px}
    .power svg{width:28px;height:28px}
    .lime-state .state{font-size:24px}
    .lime-head b{font-size:15px}
    .addr{max-width:110px}
    .sheet{padding:16px;gap:12px;border-radius:20px}
    .sheet-head p{display:none}
    .kinds{gap:8px}
    .kind{flex-direction:row;align-items:center;gap:8px;padding:10px 12px}
    .kind svg{width:18px;height:18px;margin:0}
    .kind b{font-size:13.5px}
    .kind span{display:none}
    .approw{padding:6px 7px;gap:9px}
  }
  @media (prefers-reduced-motion:reduce){
    *{animation:none!important;transition:none!important}
  }
</style>
</head>
<body>
<div class="wrap">
  <header class="topbar">
    <div class="brand">
      <span class="logo"><img src="/logo.svg" alt=""></span>
      DNS Router
    </div>
    <button class="iconbtn" type="button" id="settingsBtn" aria-label="تنظیمات" aria-haspopup="dialog" aria-controls="settingsModal">
      <svg class="ico" viewBox="0 0 24 24" aria-hidden="true"><path d="M4 7h9M17 7h3M4 17h3M11 17h9"/><circle cx="15" cy="7" r="2"/><circle cx="9" cy="17" r="2"/></svg>
    </button>
  </header>

  <section class="hero">
    <h1>DNS فقط برای مواردی که <span>خودت انتخاب می‌کنی</span></h1>
    <p>بقیه سایت‌ها و برنامه‌ها همان DNS همیشگی سیستم را می‌بینند.</p>
  </section>

  <div class="toolbar">
    <div class="filters">
      <div class="tabs" role="group" aria-label="فیلتر مسیرها">
        <button class="tab" type="button" data-f="all" aria-pressed="true">همه</button>
        <button class="tab" type="button" data-f="domain" aria-pressed="false">سایت‌ها</button>
        <button class="tab" type="button" data-f="app" aria-pressed="false">برنامه‌ها</button>
      </div>
      <div class="seg" role="group" aria-label="حالت مسیرها">
        <button class="mode" type="button" data-m="whitelist" aria-pressed="true">لیست سفید</button>
        <button class="mode" type="button" data-m="blacklist" aria-pressed="false">لیست سیاه</button>
      </div>
    </div>
    <button class="add" id="addBtn" type="button" aria-haspopup="dialog" aria-controls="addModal">
      <svg class="ico" viewBox="0 0 24 24" aria-hidden="true"><path d="M12 5v14M5 12h14"/></svg>
      افزودن سایت یا برنامه
    </button>
  </div>

  <section class="board" aria-label="مسیرها">
    <div class="rules-col">
      <ul class="routes" id="rules"></ul>
      <div class="empty-state" id="empty">
        <span class="eicon"><svg viewBox="0 0 24 24" aria-hidden="true"><path d="M12 21s7-5.4 7-11a7 7 0 1 0-14 0c0 5.6 7 11 7 11Z"/><circle cx="12" cy="10" r="2.6"/></svg></span>
        <b id="emptyTitle">هنوز مسیری نساختی</b>
        <p id="emptyText">اولین سایت یا برنامه‌ای را که می‌خواهی از DNS خودت رد شود اضافه کن.</p>
        <button type="button" id="emptyAdd">افزودن اولین مسیر</button>
      </div>
    </div>

    <div class="wires" aria-hidden="true"><svg id="wires" preserveAspectRatio="none"></svg></div>

    <div class="dns-col">
      <section class="lime" id="dnsCard">
        <div class="lime-head">
          <b>DNS شما</b>
          <div class="addr-pill">
            <button class="addr" type="button" id="dnsVal" title="ویرایش DNS سفارشی" aria-haspopup="dialog" aria-controls="dnsModal" aria-expanded="false">—</button>
            <button class="copy" type="button" id="copyBtn" aria-label="کپی آدرس سرور DNS">
              <svg class="ico" viewBox="0 0 24 24" aria-hidden="true" style="width:15px;height:15px"><rect x="8" y="8" width="12" height="12" rx="2"/><path d="M16 8V6a2 2 0 0 0-2-2H6a2 2 0 0 0-2 2v8a2 2 0 0 0 2 2h2"/></svg>
            </button>
          </div>
        </div>
        <div class="lime-main">
          <button class="power" id="powerBtn" role="switch" aria-checked="false" aria-label="روشن یا خاموش کردن DNS Router">
            <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M12 3v8M6.3 6.8a8 8 0 1 0 11.4 0"/></svg>
          </button>
          <div class="lime-state">
            <div class="state" id="dnsState">خاموش</div>
            <div class="count" id="activeCount">۰ مسیر فعال</div>
          </div>
        </div>
        <p class="lime-note" id="dnsHint">بدون DNS سفارشی، همه‌چیز از DNS سیستم می‌رود.</p>
      </section>

      <section class="sys" id="sysCard">
        <b>DNS سیستم</b>
        <span class="sys-note" id="sysNote">بقیه ترافیک · بدون هیچ تغییری</span>
      </section>
    </div>
  </section>

  <section class="usage" id="usagePanel" hidden aria-label="مصرف سرویس DNS">
    <div class="usage-top">
      <div class="ring" id="xuRing" style="--p:0" role="img" aria-label="نسبت مصرف این دوره">
        <div class="ring-in">
          <b id="xuPercent">—</b>
          <span>مصرف</span>
        </div>
      </div>
      <div class="usage-title">
        <h2>مصرف سرویس DNS</h2>
        <div class="usage-big">
          <b id="xuUsed">—</b>
          <span id="xuOf"></span>
        </div>
        <p class="usage-sub" id="xuSession">سرویس DNS سفارشی</p>
      </div>
    </div>
    <div class="ustats">
      <div class="ustat"><span>اتصال</span><b id="xuConn">—</b></div>
      <div class="ustat"><span>تا پایان دوره</span><b id="xuDays">—</b></div>
      <div class="ustat"><span id="xuRxLabel">دریافت</span><b id="xuRx">—</b></div>
      <div class="ustat"><span id="xuTxLabel">ارسال</span><b id="xuTx">—</b></div>
    </div>
    <p class="hint" id="xuMsg" hidden></p>
  </section>
</div>

<div class="modal" id="settingsModal" hidden>
  <div class="sheet" role="dialog" aria-modal="true" aria-labelledby="settingsTitle">
    <div class="sheet-head">
      <div>
        <h2 id="settingsTitle">تنظیمات</h2>
        <p>پنل مصرف سرویس DNS.</p>
      </div>
      <button class="ib" type="button" id="closeSettings" aria-label="بستن"><svg class="ico" viewBox="0 0 24 24" aria-hidden="true"><path d="M6 6l12 12M18 6 6 18"/></svg></button>
    </div>

    <div class="set-block">
      <label class="set-label" for="usageurl">پنل مصرف (اختیاری)</label>
      <form class="dns-form" id="usageForm">
        <input id="usageurl" dir="ltr" placeholder="https://…" autocomplete="off">
        <button type="submit">ذخیره</button>
      </form>
      <p class="hint">آدرس پایهٔ پنل همان سرویس DNS برای نمایش مصرف (توکن: فایل dns-token کنار config.json)؛ خالی یعنی بدون نمایش مصرف.</p>
    </div>
  </div>
</div>

<div class="modal" id="dnsModal" hidden>
  <div class="sheet" role="dialog" aria-modal="true" aria-labelledby="dnsTitle">
    <div class="sheet-head">
      <div>
        <h2 id="dnsTitle">DNS سفارشی</h2>
        <p>سروری که مسیرهای روشن از آن عبور می‌کنند.</p>
      </div>
      <button class="ib" type="button" id="closeDns" aria-label="بستن"><svg class="ico" viewBox="0 0 24 24" aria-hidden="true"><path d="M6 6l12 12M18 6 6 18"/></svg></button>
    </div>
    <div class="set-block">
      <form class="dns-form" id="dnsForm">
        <input id="customdns" dir="ltr" placeholder="1.1.1.1, 8.8.8.8 یا https://…" autocomplete="off">
        <button type="submit">ذخیره</button>
      </form>
      <p class="hint">چند آدرس را با کاما جدا کن. بدون DNS سفارشی، همه‌چیز از DNS سیستم می‌رود. با تغییر DNS، آدرس پنل مصرف پاک می‌شود.</p>
    </div>
  </div>
</div>

<div class="modal" id="addModal" hidden>
  <div class="sheet" role="dialog" aria-modal="true" aria-labelledby="addTitle">
    <div class="sheet-head">
      <div>
        <h2 id="addTitle">افزودن مسیر</h2>
        <p>سایت را با دامنه اضافه کن؛ برنامه را از لیست برنامه‌ها انتخاب کن.</p>
      </div>
      <button class="ib" type="button" id="closeAdd" aria-label="بستن"><svg class="ico" viewBox="0 0 24 24" aria-hidden="true"><path d="M6 6l12 12M18 6 6 18"/></svg></button>
    </div>
    <div class="kinds" role="tablist" aria-label="نوع مسیر">
      <button class="kind" type="button" role="tab" id="kindDomain" data-k="domain" aria-selected="true" aria-controls="paneDomain">
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="12" cy="12" r="9"/><path d="M3.6 9h16.8M3.6 15h16.8M12 3a15 15 0 0 1 0 18M12 3a15 15 0 0 0 0 18"/></svg>
        <b>سایت</b>
        <span>دامنه، مثل chatgpt.com</span>
      </button>
      <button class="kind" type="button" role="tab" id="kindApp" data-k="app" aria-selected="false" aria-controls="paneApp">
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="3" y="4" width="18" height="16" rx="3"/><path d="M3 9h18M7 7h.01M10 7h.01"/></svg>
        <b>برنامه</b>
        <span>انتخاب از برنامه‌های نصب‌شده و در حال اجرا</span>
      </button>
    </div>
    <div class="pane" id="paneDomain" role="tabpanel" aria-labelledby="kindDomain">
      <label class="field">
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M10 13a5 5 0 0 0 7.5.5l3-3a5 5 0 0 0-7-7l-1.7 1.7"/><path d="M14 11a5 5 0 0 0-7.5-.5l-3 3a5 5 0 0 0 7 7l1.7-1.7"/></svg>
        <input id="rvalue" placeholder="chatgpt.com" autocomplete="off" spellcheck="false" aria-label="دامنه سایت">
      </label>
      <p class="prev" id="domainPrev">آدرس کامل هم قبول است؛ فقط دامنه ذخیره می‌شود.</p>
      <button class="primary" type="button" id="addDomain" disabled>افزودن سایت</button>
    </div>
    <div class="pane" id="paneApp" role="tabpanel" aria-labelledby="kindApp" hidden>
      <label class="field">
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="11" cy="11" r="7"/><path d="m20 20-3.2-3.2"/></svg>
        <input id="appFilter" placeholder="جستجوی برنامه…" autocomplete="off" aria-label="جستجوی برنامه">
      </label>
      <div class="app-meta"><span id="appCount">در حال خواندن…</span><span id="appHint">با کلیک اضافه می‌شود</span></div>
      <ul class="apps" id="appList"></ul>
      <p class="empty" id="appEmpty" hidden>برنامه‌ای پیدا نشد.</p>
    </div>
  </div>
</div>

<div id="status" role="status" aria-live="polite"></div>
<script>
var cfg = { rules: [] };
var filter = 'all';
var health = null; // null = checking, true = custom DNS answers, false = dead
var labels = {};   // process name -> desktop title, filled from /api/apps
var TRASH = '<svg class="ico" viewBox="0 0 24 24" aria-hidden="true" style="width:16px;height:16px"><path d="M4 7h16M10 11v6M14 11v6M6 7l1 12a2 2 0 0 0 2 2h6a2 2 0 0 0 2-2l1-12M9 7V5a2 2 0 0 1 2-2h2a2 2 0 0 1 2 2v2"/></svg>';

function $(id) { return document.getElementById(id); }
function fa(n) { return Number(n).toLocaleString('fa-IR'); }

async function api(path, opts) {
  var r = await fetch(path, opts);
  var j = await r.json();
  if (!r.ok) throw new Error(j.error || r.status);
  return j;
}

var toastTimer = null;
function say(msg, ok) {
  var el = $('status');
  el.textContent = msg;
  el.className = 'show ' + (ok === false ? 'bad' : 'ok');
  clearTimeout(toastTimer);
  toastTimer = setTimeout(function () { el.className = ''; }, 2600);
}

// The wire layer is decoration only: each rule row sends a trace to the DNS it
// really resolves through, so toggling, filtering or changing mode redraws it.
// The cards sit left of the wires, rows right of them; traces fan into the card.
function drawWires() {
  var svg = $('wires');
  if (!svg || svg.offsetParent === null) return;
  var box = svg.getBoundingClientRect();
  var w = box.width, h = box.height;
  if (!w || !h) return;
  svg.setAttribute('viewBox', '0 0 ' + w + ' ' + h);

  function z(el, pad) {
    var r = el.getBoundingClientRect();
    return { top: r.top - box.top + pad, bottom: r.bottom - box.top - pad };
  }
  var customZone = z($('dnsCard'), 64);
  var systemZone = z($('sysCard'), 30);
  var paused = !!(cfg && cfg.paused);

  var on = [], off = [];
  var list = $('rules');
  var lb = list.getBoundingClientRect();
  var rows = list.querySelectorAll('.route');
  for (var i = 0; i < rows.length; i++) {
    var r = rows[i].getBoundingClientRect();
    if (r.bottom < lb.top || r.top > lb.bottom) continue;
    // Power off means every query falls back to the system DNS, so no trace
    // should point at the custom card while paused.
    var toCustom = rows[i].classList.contains('to-custom') && !paused;
    (toCustom ? on : off).push({ y: r.top + r.height / 2 - box.top, custom: toCustom });
  }

  function fan(list, zone) {
    var top = zone.top, span = Math.max(8, zone.bottom - zone.top);
    return list.map(function (item, i) {
      var t = list.length === 1 ? 0.5 : (i + 0.5) / list.length;
      return { y1: item.y, y2: top + span * t, custom: item.custom };
    });
  }

  var html = '';
  fan(on, customZone).concat(fan(off, systemZone)).forEach(function (p) {
    var c = (w / 2).toFixed(1);
    var d = 'M' + w + ' ' + p.y1.toFixed(1) +
            ' C' + c + ' ' + p.y1.toFixed(1) +
            ', ' + c + ' ' + p.y2.toFixed(1) +
            ', 0 ' + p.y2.toFixed(1);
    if (p.custom) {
      html += '<path d="' + d + '" fill="none" stroke="#C6F432" stroke-width="8" opacity=".14"/>';
      html += '<path class="fl" d="' + d + '" fill="none" stroke="#C6F432" stroke-width="2"/>';
    } else {
      html += '<path class="fo" d="' + d + '" fill="none" stroke="#5E636D" stroke-width="2"/>';
    }
  });
  svg.innerHTML = html;
}

function render() {
  var all = cfg.rules || [];
  var paused = !!cfg.paused;
  var black = cfg.mode === 'blacklist';
  // The two lists are independent: show only the mode's own entries, but keep
  // the original index so toggle/delete hit the right rule.
  var mine = all.map(function (r, i) { return { r: r, i: i }; }).filter(function (x) {
    return !x.r.mode || x.r.mode === cfg.mode;
  });
  var ul = $('rules');
  var keepTop = ul.scrollTop;
  ul.textContent = '';
  var shown = 0;
  var active = 0;

  mine.forEach(function (x) {
    var r = x.r, i = x.i;
    var on = r.enabled;                       // the rule itself is switched on
    var custom = !!cfg.custom_dns && (on !== black); // its target once the power is on
    if (r.enabled) active++;
    if (filter !== 'all' && r.type !== filter) return;
    shown++;

    var li = document.createElement('li');
    li.className = 'route' + (custom ? ' to-custom' : '');

    var name = r.type === 'app' ? (labels[r.value.toLowerCase()] || r.value) : r.value;
    var av = document.createElement('span');
    av.className = 'av';
    av.textContent = name.charAt(0).toUpperCase();

    var tx = document.createElement('div');
    tx.className = 'rtext';
    var nm = document.createElement('div');
    nm.className = 'rname';
    nm.textContent = name;
    nm.title = name;
    var meta = document.createElement('div');
    meta.className = 'rmeta';
    // Paused: even custom routes fall back to the system DNS. Blacklist: an
    // off route is outside the blacklist, so it still goes through the custom
    // DNS — say that out loud instead of looking like a disabled route.
    var target = custom
      ? (paused ? 'DNS سیستم · پاور خاموش'
        : (black ? 'از DNS شما · خارج از لیست سیاه' : 'از DNS شما'))
      : 'DNS سیستم';
    meta.textContent = (r.type === 'app' ? 'برنامه' : 'سایت') + ' · ' + target;
    tx.append(nm, meta);

    var del = document.createElement('button');
    del.className = 'del';
    del.setAttribute('aria-label', 'حذف ' + name);
    del.innerHTML = TRASH;
    del.onclick = function () { delRule(i); };

    var sw = document.createElement('button');
    sw.className = 'sw';
    sw.setAttribute('role', 'switch');
    sw.setAttribute('aria-checked', r.enabled ? 'true' : 'false');
    sw.setAttribute('aria-label', (r.enabled ? 'خاموش کردن ' : 'روشن کردن ') + name);
    sw.onclick = function () { toggleRule(i); };

    li.append(av, tx, del, sw);
    ul.append(li);
  });
  ul.scrollTop = keepTop;

  var empty = $('empty');
  empty.hidden = shown > 0;
  if (!mine.length) {
    $('emptyTitle').textContent = black ? 'لیست سیاه خالی است' : 'هنوز مسیری نساختی';
    $('emptyText').textContent = black
      ? 'در لیست سیاه همه‌چیز از DNS تو می‌رود؛ مواردی که باید از DNS سیستم بروند را اضافه کن.'
      : 'اولین سایت یا برنامه‌ای را که می‌خواهی از DNS خودت رد شود اضافه کن.';
  } else {
    $('emptyTitle').textContent = 'در این دسته چیزی نیست';
    $('emptyText').textContent = 'فیلتر را عوض کن یا یک مسیر تازه اضافه کن.';
  }

  var connected = !!cfg.custom_dns && !paused;
  var state = !cfg.custom_dns ? 'تنظیم نشده'
    : paused ? 'خاموش'
    : health === false ? 'قطع'
    : health ? 'متصل'
    : 'بررسی…';

  document.querySelectorAll('.mode').forEach(function (b) {
    b.setAttribute('aria-pressed', b.getAttribute('data-m') === (black ? 'blacklist' : 'whitelist') ? 'true' : 'false');
  });
  $('sysNote').textContent = paused
    ? 'همهٔ ترافیک · پاور خاموش'
    : (black ? 'فقط مسیرهای روشن لیست سیاه' : 'بقیه ترافیک · بدون هیچ تغییری');
  $('dnsVal').textContent = cfg.custom_dns || '—';
  $('dnsVal').title = cfg.custom_dns ? 'ویرایش DNS سفارشی: ' + cfg.custom_dns : 'ویرایش DNS سفارشی';
  $('dnsState').textContent = state;
  $('activeCount').textContent = black
    ? 'لیست سیاه · ' + fa(active) + ' مسیر روشن'
    : fa(active) + ' مسیر فعال';
  $('powerBtn').setAttribute('aria-checked', connected ? 'true' : 'false');
  $('dnsCard').classList.toggle('off', !connected);
  $('dnsHint').textContent = !cfg.custom_dns
    ? 'بدون DNS سفارشی، همه‌چیز از DNS سیستم می‌رود.'
    : (paused
      ? 'پاور خاموش است؛ ترافیک از DNS سیستم رد می‌شود.'
      : (health === false
        ? 'این DNS جواب نمی‌دهد؛ مسیرها کار نمی‌کنند.'
        : (black ? 'همه‌ی ترافیک از این سرور می‌رود، به‌جز موارد لیست‌شده.' : 'ترافیک موارد انتخاب‌شده از این سرور عبور می‌کند.')));

  var sys = (cfg.default_upstreams || []).join(' · ');
  $('sysCard').title = sys ? 'DNS سیستم: ' + sys : '';

  requestAnimationFrame(drawWires);
}

async function load() {
  try {
    cfg = await api('/api/config');
    render();
    checkHealth();
  } catch (e) { say('خطا در خواندن کانفیگ: ' + e.message, false); }
}

// Real check: does the custom DNS answer a query? No fake "connected" badge.
async function checkHealth() {
  try {
    var h = await api('/api/health');
    health = !!h.ok;
  } catch (e) { health = false; }
  render();
}

async function saveDNS(value) {
  try {
    cfg = await api('/api/config', {
      method: 'POST',
      headers: {'Content-Type': 'application/json'},
      body: JSON.stringify({ custom_dns: value })
    });
    closeDNS();
    render();
    health = null;
    checkHealth();
    loadUsage();
    say('DNS سفارشی ذخیره شد ✓');
  } catch (e) { say(e.message, false); }
}

async function saveUsage(value) {
  try {
    cfg = await api('/api/config', {
      method: 'POST',
      headers: {'Content-Type': 'application/json'},
      body: JSON.stringify({ usage_url: value })
    });
    $('usageurl').value = cfg.usage_url || '';
    closeSettings();
    loadUsage();
    say('آدرس پنل ذخیره شد ✓');
  } catch (e) { say(e.message, false); }
}

async function toggleRule(i) {
  try {
    cfg = await api('/api/rules/' + i + '/toggle', { method: 'POST' });
    var reset = cfg.reset || 0;
    delete cfg.reset;
    render();
    var r = cfg.rules[i];
    // Name the destination, not the switch: in blacklist mode "off" means the
    // custom DNS, and saying "disabled" made the route look like it did nothing.
    var black = cfg.mode === 'blacklist';
    var custom = !!cfg.custom_dns && !cfg.paused && (r.enabled !== black);
    say('این مورد حالا از ' + (custom ? 'DNS شما' : 'DNS سیستم') + ' می‌رود' +
      (reset ? ' · اتصال‌های باز برنامه ریست شد' : ''));
  } catch (e) { say(e.message, false); }
}

async function delRule(i) {
  try {
    cfg = await api('/api/rules/' + i, { method: 'DELETE' });
    render();
    say('حذف شد ✓');
  } catch (e) { say(e.message, false); }
}

async function togglePower() {
  if (!cfg.custom_dns) {
    openDNS();
    return say('اول یک DNS سفارشی بگذار', false);
  }
  try {
    cfg = await api('/api/config', {
      method: 'POST',
      headers: {'Content-Type': 'application/json'},
      body: JSON.stringify({ paused: !cfg.paused })
    });
    render();
    say(cfg.paused ? 'DNS Router خاموش شد' : 'DNS Router روشن شد');
    if (!cfg.paused) { health = null; checkHealth(); }
    loadUsage();
  } catch (e) { say(e.message, false); }
}

async function setMode(m) {
  if (cfg.mode === m) return;
  try {
    cfg = await api('/api/config', {
      method: 'POST',
      headers: {'Content-Type': 'application/json'},
      body: JSON.stringify({ mode: m })
    });
    $('rules').scrollTop = 0;
    render();
    say(m === 'blacklist' ? 'حالت لیست سیاه فعال شد' : 'حالت لیست سفید فعال شد');
  } catch (e) { say(e.message, false); }
}

function setFilter(f) {
  filter = f;
  var tabs = document.querySelectorAll('.tab');
  for (var i = 0; i < tabs.length; i++) {
    tabs[i].setAttribute('aria-pressed', tabs[i].getAttribute('data-f') === f ? 'true' : 'false');
  }
  render();
}

document.querySelectorAll('.tab').forEach(function (t) {
  t.onclick = function () {
    $('rules').scrollTop = 0;
    setFilter(t.getAttribute('data-f'));
  };
});
document.querySelectorAll('.mode').forEach(function (b) {
  b.onclick = function () { setMode(b.getAttribute('data-m')); };
});

// --- add-rule dialog: a separate flow per kind ---
var apps = null; // null = not fetched yet for this open
var installed = []; // apps installed on the system, running or not

function cleanDomain(v) {
  v = String(v).trim().toLowerCase();
  var i = v.indexOf('://');
  if (i >= 0) v = v.slice(i + 3);
  return v.split(/[/?#]/)[0].replace(/^\*\./, '').replace(/\.$/, '');
}
function validDomain(v) {
  return /^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?(\.[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)+$/.test(v);
}
function updateDomainPreview() {
  var raw = $('rvalue').value.trim();
  var v = cleanDomain(raw);
  var ok = validDomain(v);
  $('addDomain').disabled = !ok;
  var p = $('domainPrev');
  p.classList.toggle('bad', !!raw && !ok);
  if (!raw) {
    p.textContent = 'آدرس کامل هم قبول است؛ فقط دامنه ذخیره می‌شود.';
  } else if (ok) {
    p.innerHTML = 'ذخیره می‌شود: <b></b> · شامل زیردامنه‌ها';
    p.querySelector('b').textContent = v;
  } else {
    p.textContent = 'دامنهٔ معتبر نیست؛ مثل chatgpt.com وارد کن.';
  }
}
async function submitDomain() {
  var v = cleanDomain($('rvalue').value);
  if (!validDomain(v)) return;
  try {
    cfg = await api('/api/rules', {
      method: 'POST',
      headers: {'Content-Type': 'application/json'},
      body: JSON.stringify({ type: 'domain', value: v })
    });
    $('rvalue').value = '';
    updateDomainPreview();
    setFilter('all');
    $('rules').scrollTop = $('rules').scrollHeight;
    say('سایت «' + v + '» اضافه شد ✓');
  } catch (e) { say(e.message, false); }
}

// appStates maps a process name to its route in the current list: "on" when a
// rule is enabled, "off" when it exists but was switched off.
function appStates() {
  var st = {};
  (cfg.rules || []).forEach(function (r) {
    if (r.type !== 'app' || (r.mode && r.mode !== cfg.mode)) return;
    var k = r.value.toLowerCase();
    if (r.enabled) st[k] = 'on';
    else if (st[k] !== 'on') st[k] = 'off';
  });
  return st;
}
function appRow(name, label, icon, live, state) {
  var li = document.createElement('li');
  var b = document.createElement('button');
  b.type = 'button';
  b.className = 'approw' + (state === 'off' ? ' off' : '');
  b.disabled = state === 'on';
  var av = document.createElement('span');
  av.className = 'av';
  av.textContent = (label || name).charAt(0).toUpperCase();
  if (icon) {
    av.classList.add('hasimg');
    var im = document.createElement('img');
    im.alt = '';
    im.loading = 'lazy';
    im.src = icon;
    im.onerror = function () { av.classList.remove('hasimg'); im.remove(); };
    av.append(im);
  } else {
    av.setAttribute('style', avatarStyle(name));
  }
  if (live) {
    var dot = document.createElement('i');
    dot.className = 'live';
    dot.title = 'در حال اجرا';
    av.append(dot);
  }
  var tx = document.createElement('span'); tx.className = 'tx';
  var nm = document.createElement('span'); nm.className = 'nm'; nm.textContent = label || name;
  tx.append(nm);
  if (label && label !== name) {
    var sub = document.createElement('span'); sub.className = 'sub'; sub.textContent = name;
    tx.append(sub);
  }
  var go = document.createElement('span'); go.className = 'go';
  go.textContent = state === 'on' ? '✓ اضافه شده' : state === 'off' ? 'فعال کردن' : 'افزودن +';
  b.append(av, tx, go);
  b.onclick = function () { addApp(name, label || name); };
  li.append(b);
  return li;
}
// A stable hue per app name keeps the list scannable without any icon assets.
function avatarStyle(name) {
  var h = 0;
  for (var i = 0; i < name.length; i++) h = (h * 31 + name.charCodeAt(i)) % 360;
  return 'background:hsl(' + h + ',38%,15%);color:hsl(' + h + ',68%,66%);border-color:hsl(' + h + ',30%,24%)';
}
function appGroup(text, count) {
  var li = document.createElement('li');
  li.className = 'grp';
  var s = document.createElement('span'); s.textContent = text;
  var n = document.createElement('span'); n.className = 'n'; n.textContent = fa(count);
  li.append(s, n);
  return li;
}
function renderApps() {
  var q = $('appFilter').value.trim().toLowerCase();
  var have = appStates();
  var installedMap = {}, runningSet = {};
  (installed || []).forEach(function (a) {
    installedMap[a.name.toLowerCase()] = { label: a.label || a.name, icon: a.icon || '' };
  });
  (apps || []).forEach(function (n) { runningSet[n.toLowerCase()] = true; });

  // Running apps first, then installed apps with a desktop entry; bare
  // processes (daemons, helpers) stay searchable but out of the browse list.
  var runningApps = [], installedOnly = [], otherProcs = [];
  (apps || []).forEach(function (n) {
    var meta = installedMap[n.toLowerCase()];
    (meta ? runningApps : otherProcs).push({ name: n, label: meta ? meta.label : '', icon: meta ? meta.icon : '', live: !!meta });
  });
  (installed || []).forEach(function (a) {
    if (!runningSet[a.name.toLowerCase()]) installedOnly.push({ name: a.name, label: a.label || a.name, icon: a.icon || '', live: false });
  });
  function byLabel(a, b) { return a.label.localeCompare(b.label, 'fa'); }
  runningApps.sort(byLabel);
  installedOnly.sort(byLabel);
  otherProcs.sort(function (a, b) { return a.name.toLowerCase().localeCompare(b.name.toLowerCase()); });

  function hit(row) {
    return !q || row.name.toLowerCase().indexOf(q) >= 0 || row.label.toLowerCase().indexOf(q) >= 0;
  }
  var rApps = runningApps.filter(hit), iApps = installedOnly.filter(hit), procs = otherProcs.filter(hit);
  var ul = $('appList');
  ul.textContent = '';
  if (rApps.length) {
    ul.append(appGroup('در حال اجرا', rApps.length));
    rApps.forEach(function (a) { ul.append(appRow(a.name, a.label, a.icon, true, have[a.name.toLowerCase()])); });
  }
  if (iApps.length) {
    ul.append(appGroup('نصب‌شده', iApps.length));
    iApps.forEach(function (a) { ul.append(appRow(a.name, a.label, a.icon, false, have[a.name.toLowerCase()])); });
  }
  if (q && procs.length) {
    ul.append(appGroup('سایر پروسه‌ها', procs.length));
    procs.forEach(function (a) { ul.append(appRow(a.name, '', '', true, have[a.name.toLowerCase()])); });
  }
  var matches = rApps.length + iApps.length + (q ? procs.length : 0);
  var total = runningApps.length + installedOnly.length + otherProcs.length;
  $('appEmpty').hidden = matches > 0;
  $('appEmpty').textContent = q ? 'با «' + $('appFilter').value.trim() + '» برنامه‌ای پیدا نشد؛ نام پروسه را هم می‌توانی جستجو کنی.' : 'برنامه‌ای پیدا نشد.';
  $('appCount').textContent = fa(matches) + ' برنامه' + (q ? ' از ' + fa(total) : '');
  $('appHint').textContent = (cfg.mode === 'blacklist' ? 'به لیست سیاه' : 'به لیست سفید') + ' اضافه می‌شود';
}
async function loadApps() {
  $('appCount').textContent = 'در حال خواندن…';
  $('appEmpty').hidden = true;
  $('appList').textContent = '';
  try {
    var r = await api('/api/apps');
    apps = r.apps || [];
    installed = r.installed || [];
  } catch (e) { apps = []; installed = []; say('خواندن لیست برنامه‌ها ممکن نشد', false); }
  renderApps();
}
async function addApp(name, display) {
  display = display || name;
  var enabling = appStates()[name.toLowerCase()] === 'off';
  try {
    cfg = await api('/api/rules', {
      method: 'POST',
      headers: {'Content-Type': 'application/json'},
      body: JSON.stringify({ type: 'app', value: name })
    });
    setFilter('all');
    $('rules').scrollTop = $('rules').scrollHeight;
    renderApps();
    say('برنامه «' + display + '» ' + (enabling ? 'فعال شد' : 'اضافه شد') + ' ✓');
  } catch (e) { say(e.message, false); }
}

function setAddKind(k) {
  $('kindDomain').setAttribute('aria-selected', k === 'domain' ? 'true' : 'false');
  $('kindApp').setAttribute('aria-selected', k === 'app' ? 'true' : 'false');
  $('paneDomain').hidden = k !== 'domain';
  $('paneApp').hidden = k !== 'app';
  if (k === 'domain') {
    updateDomainPreview();
    $('rvalue').focus();
  } else {
    if (!apps) loadApps();
    $('appFilter').focus();
  }
}
function openAdd() {
  $('addModal').hidden = false;
  $('addBtn').setAttribute('aria-expanded', 'true');
  apps = null;
  $('appFilter').value = '';
  setAddKind('domain');
}
function closeAdd() {
  $('addModal').hidden = true;
  $('addBtn').setAttribute('aria-expanded', 'false');
}

$('addBtn').onclick = openAdd;
$('emptyAdd').onclick = openAdd;
$('closeAdd').onclick = closeAdd;
$('addModal').addEventListener('click', function (e) { if (e.target === $('addModal')) closeAdd(); });
document.addEventListener('keydown', function (e) {
  if (e.key !== 'Escape') return;
  if (!$('addModal').hidden) closeAdd();
  else if (!$('dnsModal').hidden) closeDNS();
  else if (!$('settingsModal').hidden) closeSettings();
});
$('kindDomain').onclick = function () { setAddKind('domain'); };
$('kindApp').onclick = function () { setAddKind('app'); };
$('rvalue').addEventListener('input', updateDomainPreview);
$('rvalue').addEventListener('keydown', function (e) {
  if (e.key === 'Enter') { e.preventDefault(); submitDomain(); }
});
$('addDomain').onclick = submitDomain;
$('appFilter').addEventListener('input', renderApps);
$('appFilter').addEventListener('keydown', function (e) {
  if (e.key !== 'Enter') return;
  e.preventDefault();
  var q = $('appFilter').value.trim().toLowerCase();
  if (!q) return;
  // Enter adds the best match, not just the first row: exact process name
  // first, then exact title, then prefix matches.
  var best = null, bestScore = 9;
  $('appList').querySelectorAll('.approw:not([disabled])').forEach(function (row) {
    var nm = row.querySelector('.nm').textContent.trim().toLowerCase();
    var sub = row.querySelector('.sub');
    var name = (sub ? sub.textContent : nm).trim().toLowerCase();
    var s = name === q ? 0 : nm === q ? 1 : name.indexOf(q) === 0 ? 2 : nm.indexOf(q) === 0 ? 3 : 4;
    if (s < bestScore) { bestScore = s; best = row; }
  });
  if (best) best.click();
});

$('powerBtn').onclick = togglePower;

function openSettings() {
  $('settingsModal').hidden = false;
  $('settingsBtn').setAttribute('aria-expanded', 'true');
  $('usageurl').value = cfg.usage_url || '';
}
function closeSettings() {
  $('settingsModal').hidden = true;
  $('settingsBtn').setAttribute('aria-expanded', 'false');
}
function openDNS() {
  $('dnsModal').hidden = false;
  $('dnsVal').setAttribute('aria-expanded', 'true');
  $('customdns').value = cfg.custom_dns || '';
  setTimeout(function () { $('customdns').focus(); $('customdns').select(); }, 40);
}
function closeDNS() {
  $('dnsModal').hidden = true;
  $('dnsVal').setAttribute('aria-expanded', 'false');
}
$('settingsBtn').onclick = openSettings;
$('dnsVal').onclick = openDNS;
$('closeSettings').onclick = closeSettings;
$('closeDns').onclick = closeDNS;
$('settingsModal').addEventListener('click', function (e) { if (e.target === $('settingsModal')) closeSettings(); });
$('dnsModal').addEventListener('click', function (e) { if (e.target === $('dnsModal')) closeDNS(); });
$('dnsForm').onsubmit = function (e) {
  e.preventDefault();
  saveDNS($('customdns').value.trim());
};
$('usageForm').onsubmit = function (e) {
  e.preventDefault();
  saveUsage($('usageurl').value.trim());
};
$('copyBtn').onclick = function () {
  if (!cfg.custom_dns) {
    openDNS();
    return say('اول یک DNS سفارشی بگذار', false);
  }
  navigator.clipboard.writeText(cfg.custom_dns).then(function () {
    say('آدرس کپی شد ✓');
  }, function () { say('کپی نشد', false); });
};

function bytesGB(n) {
  return (n / 1073741824).toLocaleString('fa-IR', {maximumFractionDigits: 1}) + ' گیگ';
}

function bytesFmt(n) {
  n = Number(n) || 0;
  if (n >= 1073741824) return (n / 1073741824).toLocaleString('fa-IR', {maximumFractionDigits: 1}) + ' گیگ';
  if (n >= 1048576) return (n / 1048576).toLocaleString('fa-IR', {maximumFractionDigits: 1}) + ' مگ';
  if (n >= 1024) return (n / 1024).toLocaleString('fa-IR', {maximumFractionDigits: 0}) + ' کیلو';
  return fa(n) + ' بایت';
}

async function loadUsage() {
  try {
    var r = await api('/api/dns-usage');
    if (!r.ok) {
      if (r.reason === 'unconfigured') { $('usagePanel').hidden = true; return; }
      $('usagePanel').hidden = false;
      $('xuMsg').hidden = false;
      $('xuMsg').textContent = r.reason === 'no_token'
        ? 'توکن پنل مصرف تنظیم نشده است. فایل dns-token را کنار config.json بگذار.'
        : 'خواندن مصرف از پنل سرویس DNS ممکن نشد.';
      $('xuRing').style.setProperty('--p', 0);
      $('xuPercent').textContent = '—';
      return;
    }
    $('usagePanel').hidden = false;
    $('xuMsg').hidden = true;
    var u = r.usage;
    $('xuUsed').textContent = bytesGB(u.used_bytes);
    $('xuOf').textContent = 'از ' + bytesGB(u.limit_bytes);
    var p = Math.max(0, Math.min(100, u.percent || 0));
    $('xuRing').style.setProperty('--p', p);
    $('xuPercent').textContent = fa(p) + '٪';
    $('xuConn').textContent = fa(u.connections || 0);
    var end = new Date(u.period_end);
    $('xuDays').textContent = isNaN(end.getTime()) ? '—' : fa(Math.max(0, Math.ceil((end - Date.now()) / 86400000))) + ' روز';
    // In/out is the DNS service's own traffic, not this machine's interfaces.
    var conn = !!u.since_at, last = !conn && !!u.last_until;
    var rx = conn ? u.since_rx_bytes : (last ? u.last_rx_bytes : 0);
    var tx = conn ? u.since_tx_bytes : (last ? u.last_tx_bytes : 0);
    $('xuRxLabel').textContent = conn ? 'دریافت این اتصال' : (last ? 'دریافت آخرین اتصال' : 'دریافت');
    $('xuTxLabel').textContent = conn ? 'ارسال این اتصال' : (last ? 'ارسال آخرین اتصال' : 'ارسال');
    $('xuRx').textContent = bytesFmt(rx || 0);
    $('xuTx').textContent = bytesFmt(tx || 0);
    var hm = function (t) { return new Date(t).toLocaleTimeString('fa-IR', {hour: '2-digit', minute: '2-digit'}); };
    $('xuSession').textContent = conn ? 'متصل از ' + hm(u.since_at)
      : (last ? 'آخرین اتصال: ' + hm(u.last_since) + ' تا ' + hm(u.last_until) + ((rx + tx) ? '' : ' · در انتظار به‌روزرسانی پنل')
      : 'سرویس DNS سفارشی');
    var tip = conn ? 'از ' + new Date(u.since_at).toLocaleString('fa-IR')
      : last ? 'از ' + new Date(u.last_since).toLocaleString('fa-IR') + ' تا ' + new Date(u.last_until).toLocaleString('fa-IR')
      : '';
    $('xuSession').title = tip;
    $('xuRx').title = tip;
    $('xuTx').title = tip;
  } catch (e) { /* keep the last shown value */ }
}

// Main rows show desktop titles when we know them; process names stay the
// fallback for daemons and for apps without a .desktop entry.
async function loadLabels() {
  try {
    var r = await api('/api/apps');
    (r.installed || []).forEach(function (a) {
      if (a.name) labels[a.name.toLowerCase()] = a.label || a.name;
    });
    render();
  } catch (e) { /* labels are cosmetic */ }
}

load();
loadUsage();
loadLabels();
// The service can change under an open window (restart, external edit): keep the
// shown state honest so the power switch never flips backwards.
setInterval(function () {
  api('/api/config').then(function (j) {
    if (JSON.stringify(j) !== JSON.stringify(cfg)) { cfg = j; render(); loadUsage(); }
  }, function () {});
}, 4000);
setInterval(function () { loadUsage(); }, 15000);
window.addEventListener('focus', function () { loadUsage(); });
document.addEventListener('visibilitychange', function () {
  if (!document.hidden) { loadUsage(); }
});
// Scrollbars stay invisible until a list actually scrolls, then fade back.
var sbTimers = new WeakMap();
document.addEventListener('scroll', function (e) {
  var el = e.target;
  if (!el || !el.classList || !el.matches('.routes,.apps,.sheet')) return;
  el.classList.add('is-scrolling');
  clearTimeout(sbTimers.get(el));
  sbTimers.set(el, setTimeout(function () { el.classList.remove('is-scrolling'); }, 700));
}, true);
var wireRaf = 0;
$('rules').addEventListener('scroll', function () {
  if (wireRaf) return;
  wireRaf = requestAnimationFrame(function () { wireRaf = 0; drawWires(); });
}, {passive: true});
window.addEventListener('resize', function () { requestAnimationFrame(drawWires); });
if (document.fonts && document.fonts.ready) document.fonts.ready.then(function () { drawWires(); });
</script>
</body>
</html>`)
