# Fixture draw

These pools, seed and draw are invented. They name no real repository and are not release evidence.
Each file carries `"fixture": true`, which the real draw and the held-out gate refuse.

`draw.json` was computed outside `tools/proof-repositories`, with Python's `hashlib`: for each
family, `int(sha256(seed + family), 16) % 5` over the slugs in byte order. `TestFixtureDraw_PRR_V1_004`
recomputes it with the tool, so the two readers must agree.
