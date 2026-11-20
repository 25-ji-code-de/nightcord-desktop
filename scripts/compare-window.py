"""Compare actual Win32 client captures against Chrome at matching DPI."""
from pathlib import Path
from PIL import Image, ImageChops, ImageStat
import json

root = Path(__file__).resolve().parents[1] / '.qa'
out = root / 'window'
rows = []
for meta in out.glob('*.json'):
    state = json.loads(meta.read_text(encoding='utf-8'))
    if not isinstance(state, dict) or 'client_origin' not in state:
        continue
    name = meta.stem
    reference = root / f'web-{round(state["dpi"]/96*100)}' / f'{name}.png'
    native = out / f'{name}-client.png'
    if not reference.exists() or not native.exists():
        continue
    with Image.open(reference) as web, Image.open(native) as actual:
        if web.size != actual.size:
            continue
        diff = ImageChops.difference(web.convert('RGB'), actual.convert('RGB'))
        diff.save(out / f'{name}-diff.png')
        pixels = diff.get_flattened_data()
        rows.append({'name':name, 'dpi':state['dpi'], 'width':web.width, 'height':web.height,
                     'web':'../'+reference.relative_to(root).as_posix(), 'native':native.name,
                     'pixels_over_16_percent':round(100*sum(max(p)>16 for p in pixels)/(web.width*web.height),3),
                     'mean_channel_difference':round(sum(ImageStat.Stat(diff).mean)/3,4)})
(out / 'comparison.json').write_text(json.dumps(rows, indent=2), encoding='utf-8')
page = '''<!doctype html><meta charset="utf-8"><title>Nightcord 实际窗口对照</title>
<style>body{background:#211d2a;color:#eee;font:14px system-ui;margin:0}header{position:sticky;top:0;background:#312a40;padding:16px;z-index:2}main{padding:16px;overflow:auto}#pair{position:relative;width:max-content}img{display:block}#native{position:absolute;inset:0;opacity:.5}select,input{margin:0 12px}</style>
<header>Chrome / Windows 原生窗口<select id="pick"></select><label>原生透明度<input id="opacity" type="range" min="0" max="100" value="50"></label><span id="info"></span></header>
<main><p>比较相同 DPI 的真实客户区，排除系统窗口边框。原生弹窗保留可用的窗口控制圆点；字体栅格化和像素取整仍计入差分。</p><div id="pair"><img id="web"><img id="native"></div></main>
<script>const rows=DATA,pick=document.querySelector('#pick');for(const r of rows)pick.add(new Option(r.name,r.name));function show(){const r=rows.find(x=>x.name===pick.value);if(!r)return;document.querySelector('#web').src=r.web;document.querySelector('#native').src=r.native;document.querySelector('#info').textContent=r.dpi+' DPI · '+r.width+'×'+r.height+' · 差异像素 '+r.pixels_over_16_percent+'%'}pick.onchange=show;document.querySelector('#opacity').oninput=e=>document.querySelector('#native').style.opacity=e.target.value/100;show();</script>'''
(out / 'comparison.html').write_text(page.replace('DATA', json.dumps(rows)), encoding='utf-8')
print(json.dumps(rows, indent=2))
