import csv
import statistics

with open('docs/raw.csv', encoding='utf8') as f:
    rows = list(csv.DictReader(f))
assert len(rows) == 36 and all(int(r['errors']) == 0 for r in rows)
groups = {}
for r in rows:
    key = (r['workload'], r['clients'], r['depth'])
    groups.setdefault(key, []).append(int(r['ops_s']))
peak = max(map(statistics.median, groups.values()))
with open('docs/throughput.svg', 'w', encoding='utf8') as out:
    print('<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 800 460" fill="#eef4fa" font-family="monospace" font-size="15">', file=out)
    print('<rect width="800" height="460" fill="#151b24"/><text x="20" y="30">Reads   Clients   Depth      Median requests/s · Linux loopback</text>', file=out)
    for i, ((work, clients, depth), rates) in enumerate(groups.items()):
        rate = statistics.median(rates)
        print(work, clients, depth, rate)
        y = 58+i*34
        color = '#55dfde' if depth == '16' else '#ffbc69'
        print(f'<text x="20" y="{y}">{work[4:]}%</text><text x="105" y="{y}">{clients}</text><text x="195" y="{y}">{depth}</text><rect x="260" y="{y-13}" width="{420*rate/peak:.1f}" height="15" fill="{color}"/><text x="700" y="{y}">{rate:,}</text>', file=out)
    print('</svg>', file=out)
