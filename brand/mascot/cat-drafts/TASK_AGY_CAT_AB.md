# 任务：Myaoi（喵译）小猫吉祥物 · 方向 A（圆脸猫头）与 B（探头小猫）各 3 张，并补跑 C1 / C4 / C6

## 要求

- **只使用你内置的文生图子代理 / 图像生成能力。** 不要调用 oiioii、stitch、fal、OpenRouter、即梦或任何其他 MCP / API / CLI 生成服务，不产生任何费用。
- **逐张串行**，顺序：A1、A2、A3、B1、B2、B3，然后补跑 C1、C4、C6（C 的提示词在 `brand/mascot/cat-drafts/TASK_AGY_CAT.md` 对应小节）。
- A1–A3 都用下面「方向 A」同一段提示词，各自独立生成一次；B1–B3 同理用「方向 B」。不要把上一张作为参考图，不要拼图。
- 1:1 正方形，尽量 1536×1536；只能给更小尺寸时保留原生尺寸，不要放大。
- 提示词逐字使用，不要改写、补充或翻译。
- 每张只生成一次，不挑选、不重画、不修图。遇到 503 等服务错误，记录失败并继续下一张，不要反复重试同一张。
- 每张成功后立即把原图复制到 `brand/mascot/cat-drafts/agy/`，文件名 `A1.*`、`A2.*`、`A3.*`、`B1.*`、`B2.*`、`B3.*`、`C1.*`、`C4.*`、`C6.*`（扩展名按实际格式）。目录里已有的 `C2/C3/C5` 不要动。
- 只能写入 `brand/mascot/cat-drafts/agy/`，不执行 git commit。
- 完成后用中文汇报：每张的文件名、实际尺寸、生成模型；失败的如实说明原因。

## 方向 A（A1–A3 共用）

```text
Create one complete full-bleed 1:1 square image.
Background: fill the entire square with solid soft teal (#BFE3E0). Keep soft teal (#BFE3E0) clearly visible in all four square corners and every open area surrounding the character.
Subject: place one extremely simplified, cute, endearing kitten IP character on the background, reduced to one soft rounded continuous silhouette and one defining feature: a big perfectly round kitten head with a pair of short, soft, blunt rounded ears. Show only the head.
Complexity: use only 4–7 large basic shapes and at most two broad internal color regions. The whole head is one tangerine orange mass; one broad soft rounded warm cream region covers the lower half of the face around the cheeks and nose. The face is two short vertical pill-shaped eyes and one tiny round nose dot below and between them; no mouth line, whiskers, eyebrows, or other facial features. Remove every nonessential line, outline, anatomical detail, fur texture, and decoration. Keep the character readable at 32 × 32.
Color behavior: use exactly three semantic colors in the complete image: tangerine orange (#F29A4A) and warm cream (#FFF1DC) for the kitten, plus the soft teal (#BFE3E0) background. The eyes are warm cream on the orange area and the nose dot is tangerine orange on the cream area. Keep the IP, facial marks, and background clearly separated.
Composition: keep the mascot upright, seen from the front, the round head emerging from the lower-right corner, filling 75–85% of the square, with both ears fully visible and uncropped.
Style: make simplification, cuteness, and lovable baby-like appeal the strongest qualities. Use large soft forms, compact proportions, a big round head, soft cheeks, widely spaced simple eyes, thick rounded contours, and an ultra-clean graphic treatment. Prefer one clear shape over several explanatory details. Add an extremely, extremely subtle, almost imperceptible sense of depth through a barely-there neo-skeuomorphic treatment.
Finish: show only the character on the full-canvas background, with clean surfaces and normal square outer corners.
Constraints: Use no text or watermark. Add no borders, frames, cards, rounded tiles, or presentation masks. Include one character only, with no extra subjects, objects, or scenery. Use no pointed ear tips, sharp tips, whiskers, fragile lines, thin smiles, unnecessary outlines, tiny details, or decorative marks. Add no photorealistic material, fur rendering, dramatic bevel, glossy hotspot, deep occlusion, extrusion, strong three-dimensional rendering, or external cast shadow. Keep the background solid and uniform, with no texture, vignette, or lighting variation.
```

## 方向 B（B1–B3 共用）

```text
Create one complete full-bleed 1:1 square image.
Background: fill the entire square with solid butter yellow (#F8D97A). Keep butter yellow (#F8D97A) clearly visible in all four square corners and every open area surrounding the character.
Subject: place one extremely simplified, cute, endearing kitten IP character on the background, reduced to one soft rounded continuous silhouette and one defining feature: a kitten peeking up over the bottom edge of the square, showing its round head with a pair of short, soft, blunt rounded ears and two round front paws resting on the bottom edge.
Complexity: use only 4–7 large basic shapes and at most two broad internal color regions. The head and paws are one charcoal mass; the inside of both ears is one small soft warm cream region. The face is two short vertical pill-shaped eyes and one tiny round nose dot below and between them; no mouth line, whiskers, eyebrows, or other facial features. Remove every nonessential line, outline, anatomical detail, fur texture, and decoration. Keep the character readable at 32 × 32.
Color behavior: use exactly three semantic colors in the complete image: charcoal (#2E2B3A) and warm cream (#FFE9B8) for the kitten, plus the butter yellow (#F8D97A) background. The eyes and nose dot are warm cream. Keep the IP, facial marks, and background clearly separated.
Composition: keep the mascot upright, peeking up from the bottom edge toward the lower-right, head and both round paws visible, the body hidden below the bottom edge, filling 75–85% of the square, with both ears and both paws fully visible.
Style: make simplification, cuteness, and lovable baby-like appeal the strongest qualities. Use large soft forms, compact proportions, a big round head, soft cheeks, widely spaced simple eyes, thick rounded contours, and an ultra-clean graphic treatment. Prefer one clear shape over several explanatory details. Add an extremely, extremely subtle, almost imperceptible sense of depth through a barely-there neo-skeuomorphic treatment.
Finish: show only the character on the full-canvas background, with clean surfaces and normal square outer corners.
Constraints: Use no text or watermark. Add no borders, frames, cards, rounded tiles, or presentation masks. Include one character only, with no extra subjects, objects, or scenery. Use no pointed ear tips, sharp tips, whiskers, fragile lines, thin smiles, unnecessary outlines, tiny details, or decorative marks. Add no photorealistic material, fur rendering, dramatic bevel, glossy hotspot, deep occlusion, extrusion, strong three-dimensional rendering, or external cast shadow. Keep the background solid and uniform, with no texture, vignette, or lighting variation.
```
