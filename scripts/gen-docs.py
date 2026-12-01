#!/usr/bin/env python3
"""Write the app counts and app tables in Core's docs from data, so they can't drift.

Docs mark the parts this script owns:

    <!-- gen:app-count -->102<!-- /gen:app-count -->     a number inside a sentence
    <!-- gen:apps-table -->                               a block on its own lines
    ...
    <!-- /gen:apps-table -->

Everything between a pair is rewritten; nothing outside it is touched.

The data:
  docs/catalog-snapshot.json  the apps (names, one-line descriptions, categories) from the signed app
                              catalog and the site's catalog-meta.json, plus Pocket Box's tiers and
                              bundles (bundles.json, apps.nix). `--refresh` rebuilds it; the App catalog
                              workflow does that and commits it when it changes.
  internal/mcpcatalog/*.go (internal/server/mcp_catalog_*.go before Core 0.51)
                              the AI tools per app, counted from the source and checked against the
                              tool count pinned in mcp_app_catalog_golden_test.go.

  gen-docs.py                 rewrite the marked parts from the snapshot (offline)
  gen-docs.py --check         change nothing; exit 1 when a doc is out of date (CI runs this)
  gen-docs.py --refresh       fetch the catalog, the site meta and Box's files first, then rewrite
      --catalog URL|FILE      the signed catalog (default: the "catalog" release's apps.json)
      --meta URL|FILE         the site's catalog-meta.json (summaries for apps not in the catalog)
      --box DIR|URL           a pocket-homelab-box checkout, or a base URL holding bundles.json and
                              apps.nix (default: ../pocket-homelab-box when it exists, else GitHub main)
Downloads are cached for 10 minutes in ~/.cache/pocket-gen-docs (and used when the network fails).
"""
import argparse, json, os, re, sys, time, urllib.request
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
SNAPSHOT = ROOT / 'docs' / 'catalog-snapshot.json'
DOCS = [ROOT / 'README.md', *sorted((ROOT / 'docs').glob('*.md'))]
CATALOG_URL = 'https://github.com/abjelosevic88/pocket-homelab-core/releases/download/catalog/apps.json'
META_URL = 'https://pockethomelab.com/apps/catalog-meta.json'
BOX_URL = 'https://raw.githubusercontent.com/abjelosevic88/pocket-homelab-box/main'
CACHE = Path(os.environ.get('XDG_CACHE_HOME', Path.home() / '.cache')) / 'pocket-gen-docs'

CATEGORIES = [  # the catalog's categories, in the order the apps page shows them
    ('platform', 'Platform'), ('organise', 'Organise'), ('life', 'Life'), ('money', 'Money'),
    ('work', 'Work'), ('media', 'Media'), ('server', 'Server'), ('other', 'Other'),
]


# ---------- reading the sources ----------

def fetch(src: str) -> bytes:
    """A local file, or a URL (cached)."""
    if not re.match(r'https?://', src):
        return Path(src).read_bytes()
    CACHE.mkdir(parents=True, exist_ok=True)
    cached = CACHE / re.sub(r'[^A-Za-z0-9._-]+', '_', src)[-150:]
    if cached.exists() and time.time() - cached.stat().st_mtime < 600:
        return cached.read_bytes()
    try:
        req = urllib.request.Request(src, headers={'User-Agent': 'pocket-gen-docs'})
        with urllib.request.urlopen(req, timeout=30) as r:
            body = r.read()
    except OSError as e:
        if cached.exists():
            print(f'note: {src}: {e}; using the cached copy', file=sys.stderr)
            return cached.read_bytes()
        raise
    cached.write_bytes(body)
    return body


def one_line(text: str, name: str) -> str:
    """The first sentence of a description, short enough for a table cell."""
    text = ' '.join(text.split())
    text = re.sub(r'^' + re.escape(name) + r'\s*[—–-]\s*', '', text)  # "Pocket X — self-hosted …"
    text = text[:1].upper() + text[1:]
    m = re.search(r'(?<=[A-Za-z0-9)])\.(\s|$)', text)
    if m:
        text = text[:m.start() + 1]
    if len(text) <= 160:
        return text.replace('|', '/')
    head = text[:160]
    for sep in (': ', ' — ', '; ', ' (', ', '):
        cut = head.rfind(sep)
        if cut > 60:
            return (head[:cut] + ('.' if sep in (': ', ' — ', '; ', ' (') else '…')).replace('|', '/')
    return (head[:head.rfind(' ')] + '…').replace('|', '/')


def refresh(a) -> dict:
    envelope = json.loads(fetch(a.catalog))
    catalog = envelope['catalog']
    if isinstance(catalog, str):
        catalog = json.loads(catalog)
    meta = {m['slug']: m for m in json.loads(fetch(a.meta)).get('apps', [])}

    box_src = a.box
    if box_src is None:
        local = ROOT.parent / 'pocket-homelab-box'
        box_src = str(local) if (local / 'bundles.json').exists() else BOX_URL
    join = (lambda n: box_src.rstrip('/') + '/' + n) if re.match(r'https?://', box_src) else (lambda n: str(Path(box_src) / n))
    bundles = json.loads(fetch(join('bundles.json')))
    nix = fetch(join('apps.nix')).decode()
    on_box = set(re.findall(r'^  "?([a-z0-9-]+)"? = \{', nix, flags=re.M))
    titles = dict(re.findall(r'^  "?([a-z0-9-]+)"? = \{\n    title = "([^"]+)"', nix, flags=re.M))
    if not on_box:
        sys.exit('apps.nix: found no apps; has its layout changed?')

    apps = {}
    for c in catalog['apps']:
        m = meta.get(c['slug'], {})
        apps[c['slug']] = {
            'slug': c['slug'], 'name': c['name'],
            'description': one_line(c.get('description') or m.get('summary', ''), c['name']),
            'category': c.get('category') or m.get('category') or 'other',
            'page': c.get('page') or '', 'in_catalog': True,
        }
    for slug in sorted(on_box - set(apps)):  # on the box but not installable from the catalog (Pocket AI)
        m = meta.get(slug, {})
        name = m.get('name') or titles.get(slug) or 'Pocket ' + slug.title()
        apps[slug] = {
            'slug': slug, 'name': name, 'description': one_line(m.get('summary', ''), name),
            'category': m.get('category') or 'other',
            'page': f'https://pockethomelab.com/apps/{slug}/' if m else '', 'in_catalog': False,
        }
    for app in apps.values():
        app['on_box'] = app['slug'] in on_box
    return {
        'about': 'Written by scripts/gen-docs.py --refresh from the signed app catalog, the site\'s '
                 'catalog-meta.json and Pocket Box\'s bundles.json and apps.nix. Do not edit by hand.',
        'apps': sorted(apps.values(), key=lambda x: x['slug']),
        'box': {
            'base': bundles.get('base', []),
            'flagship': bundles.get('flagship', []),
            'bundles': [{'id': b['id'], 'name': b['name'], 'apps': b['apps']} for b in bundles.get('bundles', [])],
        },
    }


def mcp_tools() -> dict:
    """Read and change tools per app, counted from the reviewed MCP catalog source."""
    counts = {}
    call = re.compile(r'\bb\.(read|write|add)\(\s*"([a-z0-9_-]+)"')
    files = sorted((ROOT / 'internal' / 'mcpcatalog').glob('*.go')) or sorted((ROOT / 'internal' / 'server').glob('mcp_catalog_*.go'))
    for f in files:
        if f.name.endswith('_test.go'):
            continue
        for kind, app in call.findall(f.read_text()):
            c = counts.setdefault(app, {'read': 0, 'change': 0})
            c['read' if kind == 'read' else 'change'] += 1
    golden = (ROOT / 'internal' / 'server' / 'mcp_app_catalog_golden_test.go').read_text()
    pinned = int(re.search(r'mcpAppCatalogGoldenTools\s*=\s*(\d+)', golden).group(1))
    found = sum(c['read'] + c['change'] for c in counts.values())
    if found != pinned:
        sys.exit(f'gen-docs: counted {found} MCP tools in the MCP catalog source but the golden test pins {pinned}. '
                 'Either the golden test is behind, or a tool is declared in a way this script does not see '
                 '(it counts b.read/b.write/b.add calls).')
    return counts


# ---------- what goes between the markers ----------

def short(app: dict) -> str:
    return app['name'].removeprefix('Pocket ')


def link(app: dict) -> str:
    return f"[{short(app)}]({app['page']})" if app.get('page') else short(app)


def and_list(words: list) -> str:
    return ', '.join(words[:-1]) + ' and ' + words[-1] if len(words) > 1 else ''.join(words)


# Apps with AI tools in Core that are in neither the signed catalog nor on the box yet (built,
# running, not published). They are listed by name only; any other unknown slug is still an error.
UNLISTED = {
    'insights': ('Pocket Insights', 'Your Pocket apps read together: fixed measures across apps, answered only for an AI connection you allowed and within your privacy tiers.'),
}


def build(snap: dict, tools: dict) -> dict:
    apps = {a['slug']: a for a in snap['apps']}
    pocket = [a for a in snap['apps'] if a['slug'] != 'core']
    flagship = snap['box']['flagship']
    bundles_of = {}
    for b in snap['box']['bundles']:
        for s in b['apps']:
            bundles_of.setdefault(s, []).append(b['name'])
    for slug, (name, description) in UNLISTED.items():
        if slug in tools and slug not in apps:
            apps[slug] = {'slug': slug, 'name': name, 'description': description, 'category': 'other', 'page': '', 'in_catalog': False, 'on_box': False}
    unknown = sorted(set(tools) - set(apps))
    if unknown:
        sys.exit(f'gen-docs: MCP tools for apps the snapshot does not know: {", ".join(unknown)} (run --refresh)')
    with_tools = sorted((apps[s] for s in tools), key=lambda a: short(a).lower())

    def tier(a):
        if a['slug'] in flagship:
            return 'Flagship'
        return 'Optional' if a['on_box'] else 'Not on the box'

    def tool_cell(a):
        t = tools.get(a['slug'])
        return str(t['read'] + t['change']) if t else '–'

    out = {
        'app-count': str(len(pocket)),
        'catalog-count': str(sum(a['in_catalog'] for a in pocket)),
        'box-count': str(sum(a['on_box'] for a in pocket)),
        'flagship-count': str(len(flagship)),
        'bundle-count': str(len(snap['box']['bundles'])),
        'mcp-tool-count': str(sum(t['read'] + t['change'] for t in tools.values())),
        'mcp-app-count': str(len(tools)),
        'mcp-app-list': and_list([short(a) for a in with_tools]),
    }

    rows = ['| App | What it does | Read tools | Change tools |', '|---|---|--:|--:|']
    for a in with_tools:
        t = tools[a['slug']]
        rows.append(f"| {link(a)} | {a['description']} | {t['read']} | {t['change']} |")
    out['mcp-table'] = '\n'.join(rows)

    rows = ['| Bundle | Apps |', '|---|---|',
            f"| **Flagship** (a full box when nobody picks) | {', '.join(short(apps[s]) for s in flagship if s in apps)} |",
            f"| Lite (Pocket Box Lite) | {', '.join(short(apps[s]) for s in snap['box']['base'] if s in apps)} |"]
    for b in snap['box']['bundles']:
        rows.append(f"| {b['name']} | {', '.join(short(apps[s]) for s in b['apps'] if s in apps)} |")
    out['bundles-table'] = '\n'.join(rows)

    parts = []
    for key, label in CATEGORIES:
        group = sorted((a for a in pocket if (a['category'] if a['category'] in dict(CATEGORIES) else 'other') == key),
                       key=lambda a: short(a).lower())
        if not group:
            continue
        parts.append(f'### {label}\n\n| App | What it does | Tier | Bundles | AI tools |\n|---|---|---|---|--:|')
        for a in group:
            parts[-1] += f"\n| {link(a)} | {a['description']} | {tier(a)} | {', '.join(bundles_of.get(a['slug'], [])) or '–'} | {tool_cell(a)} |"
    out['apps-table'] = '\n\n'.join(parts)
    return out


MARK = re.compile(r'(<!-- gen:([a-z-]+) -->)(.*?)(<!-- /gen:\2 -->)', re.S)


def render(text: str, values: dict, name: str) -> str:
    def sub(m):
        key = m.group(2)
        if key not in values:
            sys.exit(f'{name}: unknown marker gen:{key} (known: {", ".join(sorted(values))})')
        body = values[key]
        if m.group(3).startswith('\n'):  # a block: keep the markers on their own lines
            body = '\n' + body + '\n'
        return m.group(1) + body + m.group(4)
    return MARK.sub(sub, text)


def main():
    p = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    p.add_argument('--check', action='store_true', help='change nothing; exit 1 when a doc or the snapshot is out of date')
    p.add_argument('--refresh', action='store_true', help='rebuild docs/catalog-snapshot.json from the catalog and Pocket Box first')
    p.add_argument('--catalog', default=CATALOG_URL)
    p.add_argument('--meta', default=META_URL)
    p.add_argument('--box', default=None)
    a = p.parse_args()

    changed = []
    if a.refresh:
        snap = refresh(a)
        new = json.dumps(snap, indent=1, ensure_ascii=False) + '\n'
        if not SNAPSHOT.exists() or SNAPSHOT.read_text() != new:
            changed.append(SNAPSHOT)
            if not a.check:
                SNAPSHOT.write_text(new)
    else:
        snap = json.loads(SNAPSHOT.read_text())

    values = build(snap, mcp_tools())
    for f in DOCS:
        text = f.read_text()
        if '<!-- gen:' not in text:
            continue
        new = render(text, values, f.name)
        if new != text:
            changed.append(f)
            if not a.check:
                f.write_text(new)

    for f in changed:
        print(('out of date: ' if a.check else 'wrote ') + str(f.relative_to(ROOT)))
    if a.check and changed:
        sys.stdout.flush()
        print('Run python3 scripts/gen-docs.py and commit the result.', file=sys.stderr)
        sys.exit(1)
    if not a.check:
        print(f"{values['app-count']} apps ({values['catalog-count']} in the catalog, {values['box-count']} on the box, "
              f"{values['flagship-count']} flagship); {values['mcp-tool-count']} AI tools in {values['mcp-app-count']} apps")


if __name__ == '__main__':
    main()
