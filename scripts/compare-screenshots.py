"""Produce a local visual review page; pixel metrics are not a parity verdict."""
from pathlib import Path
from PIL import Image, ImageChops, ImageStat
import argparse
import html
import json

parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument('--root', type=Path, default=Path(__file__).resolve().parents[1] / '.qa', help='Capture directory containing web/ and native/')
root = parser.parse_args().root.resolve()
names = [f'latest-fold-{width}' for width in [360,760,1200]]
names += [f'{panel}-{width}' for panel in ['chat','settings','search','inbox','help'] for width in [1200,900,760]]
names += [f'navigation-{classic}-{width}' for width in [320, 360, 760, 1200] for classic in ['true', 'false']]
names += [f'activity-{width}' for width in [320, 360, 760, 1200]]
names += [f'voice-{state}-{width}' for state in ['idle', 'busy', 'listening', 'microphone', 'error', 'panel', 'speaking', 'volume', 'volume-long'] for width in [320, 360, 760, 1200]]
names += [f'tools-{panel}-{width}' for panel in ['search', 'inbox', 'help', 'focus', 'filters'] for width in [320, 360, 760, 1200]]
names += [f'tools-page-{state}-{panel}-{width}' for state in ['end','more'] for panel in ['search','inbox'] for width in [360,1200]]
names += ['chat-360'] + [f'chat-hover-{width}' for width in [360, 760, 1200]]
names += [f'{panel}-{state}-{width}' for width in [1200,900,760] for panel,states in [('search',['filters','author','empty']),('help',['search','disclaimer','legal']),('settings',['indigo','square'])] for state in states]
names += [f'settings-appearance-{state}-{width}' for state in ['gray-purple','indigo','plum-orchid','toggles'] for width in [320,360,760,1200]]
names += [f'settings-{state}-{width}' for state in ['home','sound','messages','presence'] for width in [320,360,760,1200]]
names += [f'system-notifications-{state}-{width}' for state in ['guest','enabled','paused','denied'] for width in [320,360,760,1200]]
names += [f'text-style-{palette}-{width}' for width in [320,360,760,1200] for palette in ['gray-purple','indigo','plum-orchid']]
names += [f'card-palette-{state}-{palette}-{width}' for state in ['file-hover','link-hover'] for width in [320,360,760,1200] for palette in ['gray-purple','indigo','plum-orchid']]
names += [f'card-palette-{palette}-{width}' for width in [320,360,760,1200] for palette in ['gray-purple','indigo','plum-orchid']]
names += [f'mention-chip{state}-{palette}-{width}' for state in ['', '-hover'] for width in [320,360,760,1200] for palette in ['gray-purple','indigo','plum-orchid']]
names += [f'viewer-{state}-{width}' for state in ['fit','zoom','rotated','idle','loading'] for width in [320,360,760,1200]]
names += [f'guest-name-{state}-{width}' for state in ['normal','invalid','submit-hover'] for width in [320,360,760,1200]]
names += [f'dm-feedback-{state}-{width}' for state in ['status','error','long'] for width in [320,360,760,1200]]
names += [f'dm-selected-{state}-{width}' for state in ['peer','own','grouped'] for width in [320,360,760,1200]]
names += [f'dm-toast-{state}-{width}' for state in ['normal','long','hover'] for width in [320,360,760,1200]]
names += [f'notice-{state}-{width}' for state in ['mention','everyone','reply','message','presence','both'] for width in [320,360,760,1200]]
names += [f'profile-avatar-{state}-{width}' for state in ['photo','failed','invalid'] for width in [320,360,760,1200]]
names += [f'profile-{state}-{width}' for state in ['peer','self','guest','known','long','expanded'] for width in [320,360,760,1200]]
names += [f'replies-{palette}-{width}' for width in [320,360,760,1200] for palette in ['gray-purple','indigo','plum-orchid']]
names += [f'message-spacing-{width}' for width in [320,360,760,1200]]
names += [f'task-editor-{state}-{width}' for width in [320,360,600,760,1200] for state in ['new','filled','red','edit']]
names += [f'tasks-main-{state}-{width}' for width in [320,360,600,760,1200] for state in ['empty','filled','printed','clock','red']]
names += [f'tasks-{state}-{width}' for width in [1200, 900, 760] for state in ['empty', 'filled', 'printed', 'clock', 'red']]
names += [f'format-{state}-{width}' for width in [1200, 900, 760] for state in ['home', 'link', 'color', 'code', 'media']]
names += [f'format-detail-{state}-{width}x{height}' for width,height in [(320,640),(360,640),(760,640),(1200,640),(760,320)] for state in ['home','code','expanded']]
names += [f'format-editor-{state}-{palette}-{width}' for state in ['link','truecolor','music'] for palette in ['gray-purple','indigo','plum-orchid'] for width in [320,1200]]
names += [f'composer-{state}-{width}x{height}' for state in ['url-end','url-start','long-end','long-start','mixed-end','mixed-start','multiline-end','multiline-start','link'] for width,height in [(320,640),(360,640),(760,640),(1200,640),(760,320)]]
names += ['rich-'+kind for kind in ['quote','color','code','link']]
names += [f'{panel}-{width}' for panel in ['mention-picker','media-badges','sticker-picker'] for width in [1200,900,760]]
names += [f'dm-{state}-{width}' for state in ['list','thread','request','hidden','read-only','menu','off','pending','picker','reply'] for width in [320,360,760,1200]]
names += [f'{state}-{width}' for state in ['rooms-public','rooms-mine','rooms-pages','main-managed','managed-reading','room-fields','room-fields-policy'] for width in [320,360,760,1200]]
names += [f'managed-inbox-{state}-{width}' for state in ['unread','read'] for width in [320,360,760,1200]]
names += [f'managed-{state}-{width}' for state in ['latest','unread','first-unread','rich','rich-expanded'] for width in [320,360,760,1200]]
names += [f'managed-threshold-{distance}-{width}' for distance in [149,220] for width in [320,360,760,1200]]
names += [f'room-{state}-login-{width}' for state in ['entry','create'] for width in [320,360,760,1200]]
names += [f'room-admin-{state}-{width}' for state in ['details','settings','discard','members','banned','invites','member-menu','ban-confirm'] for width in [320,360,760,1200]]
names += [f'roleplay-{state}-{width}x{height}' for state in ['self','picker','invalid','messages','custom'] for width,height in [(320,640),(360,640),(760,640),(1200,640),(760,320)]]
names += [f'{state}-{width}x{height}' for state in ['file-message','audio-simple','audio-music'] for width,height in [(320,640),(360,640),(760,640),(1200,640),(760,320)]]
(root / 'diff').mkdir(parents=True, exist_ok=True)
reports = []
for name in names:
    web, native = root / 'web' / (name + '.png'), root / 'native' / (name + '.png')
    if not web.exists() or not native.exists(): continue
    with Image.open(web) as reference, Image.open(native) as actual:
        if reference.size != actual.size: raise ValueError(f'{name}: mismatched dimensions')
        diff = ImageChops.difference(reference.convert('RGB'), actual.convert('RGB'))
        diff.save(root / 'diff' / (name + '.png'))
        pixels = list(diff.get_flattened_data() if hasattr(diff, 'get_flattened_data') else diff.getdata())
        reports.append({'name': name, 'width': actual.width, 'height': actual.height,
                        'mean_channel_difference': round(sum(ImageStat.Stat(diff).mean) / 3, 4),
                        'pixels_over_16_percent': round(100 * sum(max(p) > 16 for p in pixels) / len(pixels), 3)})
(root / 'comparison.json').write_text(json.dumps(reports, indent=2), encoding='utf-8')
options = ''.join(f'<option value="{html.escape(r["name"])}">{html.escape(r["name"])}</option>' for r in reports)
page = '''<!doctype html><html lang="zh-CN"><meta charset="utf-8"><title>Nightcord 原生 / 网页对照</title>
<style>body{margin:0;background:#17151d;color:#eee;font:14px system-ui}header{position:sticky;top:0;padding:14px 20px;background:#292332;z-index:3;display:flex;gap:16px;align-items:center;flex-wrap:wrap}select,button{background:#40364f;color:white;border:1px solid #726384;padding:8px}main{padding:20px;overflow:auto}#pair{position:relative;width:max-content;max-width:none}img{display:block}#native{position:absolute;left:0;top:0;opacity:.5}.side{display:flex;gap:20px}.side #native{position:static;opacity:1!important}p{margin:12px 0;color:#bbb}#difference{display:none}</style>
<header><b>网页 / Go 原生</b><select id="pick">OPTIONS</select><button id="mode">切换并排 / 叠加</button><label>原生透明度 <input id="opacity" type="range" min="0" max="100" value="50"></label><button id="diff">显示差分</button></header>
<main><p id="metrics"></p><p>透明度 0% 为网页版，100% 为 Go 原生。字体抗锯齿、时钟时间和平台适用文案也计入差分；指标不代表功能或完整一致性验收。</p><div id="pair"><img id="web" alt="网页版"><img id="native" alt="Go 原生"></div><img id="difference" alt="像素差分"></main>
<script>const rows=DATA;const pick=document.querySelector('#pick'),pair=document.querySelector('#pair'),native=document.querySelector('#native');function show(){const name=pick.value,r=rows.find(x=>x.name===name);document.querySelector('#web').src='web/'+name+'.png';native.src='native/'+name+'.png';document.querySelector('#difference').src='diff/'+name+'.png';document.querySelector('#metrics').textContent=r.width+' × '+r.height+'；RGB 平均差 '+r.mean_channel_difference+' / 255；通道差超过 16 的像素 '+r.pixels_over_16_percent+'%'}pick.onchange=show;document.querySelector('#opacity').oninput=e=>native.style.opacity=e.target.value/100;document.querySelector('#mode').onclick=()=>pair.classList.toggle('side');document.querySelector('#diff').onclick=()=>{const d=document.querySelector('#difference');d.style.display=d.style.display==='block'?'none':'block'};show();</script></html>'''
page = page.replace('OPTIONS', options).replace('DATA', json.dumps(reports))
(root / 'comparison.html').write_text(page, encoding='utf-8')
print(f'{len(reports)} screenshot pairs: {root / "comparison.html"}')
