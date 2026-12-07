# 任务：用内置文生图子代理画 Myaoi（喵译）小猫吉祥物 · 方向 C（双色猫）C1–C6
## 要求

- **只使用你内置的文生图子代理 / 图像生成能力。** 不要调用 oiioii、stitch、fal、OpenRouter、即梦或任何其他 MCP / API / CLI 生成服务，不产生任何费用。
- **逐张串行生成**：A1 完成后再开始 A2，以此类推，不要并行。
- 下面 6 段提示词各生成 **1 张独立的正方形图**（1:1，尽量 1536×1536；服务只能给更小尺寸时保留原生尺寸，不要放大）。不要拼图，不要把上一张作为参考图。
- 提示词逐字使用，不要改写、补充或翻译。
- 每张只生成一次：不要挑选、不要重画、不要后期修图。遇到 503 等服务错误，记录失败并继续下一张，不要反复重试同一张。
- 每张成功后立即把原图从 artifact 目录复制到 `brand/mascot/cat-drafts/agy/`，文件名为 `C1.*` … `C6.*`（扩展名按实际格式）。
- 只能写入 `brand/mascot/cat-drafts/agy/`，不执行 git commit。
- 完成后用中文汇报：每张的文件名、实际尺寸、生成模型；失败的如实说明原因。

## C1

```text
Create one complete full-bleed 1:1 square image.
Background: fill the entire square with solid pale peach (#FFD9C7). Keep pale peach (#FFD9C7) clearly visible in all four square corners and every open area surrounding the character.
Subject: place one extremely simplified, cute, endearing kitten IP character on the background, reduced to one soft rounded continuous silhouette and one defining feature: a two-tone kitten head with a pair of short, soft, blunt rounded ears. Show only the head, or the head with the very top of the shoulders.
Complexity: use only 4–7 large basic shapes and at most two broad internal color regions. The head is porcelain white; the left ear and a soft rounded patch over the upper left of the face, around the left eye, are one continuous cobalt blue region. The face is two short vertical pill-shaped eyes and one tiny round nose dot below and between them; no mouth line, whiskers, eyebrows, or other facial features. Remove every nonessential line, outline, anatomical detail, fur texture, and decoration. Keep the character readable at 32 × 32.
Color behavior: use exactly three semantic colors in the complete image: porcelain white (#F7F3EA) and cobalt blue (#2F5BD3) for the kitten, plus the pale peach (#FFD9C7) background. Both eyes and the nose dot are cobalt blue; the left eye sits inside the cobalt patch and is porcelain white there. Keep the IP, facial marks, and background clearly separated.
Composition: keep the mascot upright, emerging from the lower-right corner, filling 75–85% of the square, with both ears fully visible and uncropped.
Style: make simplification, cuteness, and lovable baby-like appeal the strongest qualities. Use large soft forms, compact proportions, a big round head, soft cheeks, widely spaced simple eyes, thick rounded contours, and an ultra-clean graphic treatment. Prefer one clear shape over several explanatory details. Add an extremely, extremely subtle, almost imperceptible sense of depth through a barely-there neo-skeuomorphic treatment.
Finish: show only the character on the full-canvas background, with clean surfaces and normal square outer corners.
Constraints: Use no text or watermark. Add no borders, frames, cards, rounded tiles, or presentation masks. Include one character only, with no extra subjects, objects, or scenery. Use no pointed ear tips, sharp tips, whiskers, fragile lines, thin smiles, unnecessary outlines, tiny details, or decorative marks. Add no photorealistic material, fur rendering, dramatic bevel, glossy hotspot, deep occlusion, extrusion, strong three-dimensional rendering, or external cast shadow. Keep the background solid and uniform, with no texture, vignette, or lighting variation.
```

## C2

```text
Create one complete full-bleed 1:1 square image.
Background: fill the entire square with solid pale peach (#FFD9C7). Keep pale peach (#FFD9C7) clearly visible in all four square corners and every open area surrounding the character.
Subject: place one extremely simplified, cute, endearing kitten IP character on the background, reduced to one soft rounded continuous silhouette and one defining feature: a two-tone kitten head with a pair of short, soft, blunt rounded ears. Show only the head, or the head with the very top of the shoulders.
Complexity: use only 4–7 large basic shapes and at most two broad internal color regions. The head is split cleanly down the vertical middle into two halves: the left half, including the left ear, is cobalt blue, and the right half, including the right ear, is porcelain white, like one kitten made of two colors. The face is two short vertical pill-shaped eyes and one tiny round nose dot below and between them; no mouth line, whiskers, eyebrows, or other facial features. Remove every nonessential line, outline, anatomical detail, fur texture, and decoration. Keep the character readable at 32 × 32.
Color behavior: use exactly three semantic colors in the complete image: porcelain white (#F7F3EA) and cobalt blue (#2F5BD3) for the kitten, plus the pale peach (#FFD9C7) background. Each eye takes the opposite color of its half: the eye on the cobalt half is porcelain white, the eye on the white half is cobalt blue; the nose dot sits on the center split. Keep the IP, facial marks, and background clearly separated.
Composition: keep the mascot upright, emerging from the lower-right corner, filling 75–85% of the square, with both ears fully visible and uncropped.
Style: make simplification, cuteness, and lovable baby-like appeal the strongest qualities. Use large soft forms, compact proportions, a big round head, soft cheeks, widely spaced simple eyes, thick rounded contours, and an ultra-clean graphic treatment. Prefer one clear shape over several explanatory details. Add an extremely, extremely subtle, almost imperceptible sense of depth through a barely-there neo-skeuomorphic treatment.
Finish: show only the character on the full-canvas background, with clean surfaces and normal square outer corners.
Constraints: Use no text or watermark. Add no borders, frames, cards, rounded tiles, or presentation masks. Include one character only, with no extra subjects, objects, or scenery. Use no pointed ear tips, sharp tips, whiskers, fragile lines, thin smiles, unnecessary outlines, tiny details, or decorative marks. Add no photorealistic material, fur rendering, dramatic bevel, glossy hotspot, deep occlusion, extrusion, strong three-dimensional rendering, or external cast shadow. Keep the background solid and uniform, with no texture, vignette, or lighting variation.
```

## C3

```text
Create one complete full-bleed 1:1 square image.
Background: fill the entire square with solid soft teal (#BFE3E0). Keep soft teal (#BFE3E0) clearly visible in all four square corners and every open area surrounding the character.
Subject: place one extremely simplified, cute, endearing kitten IP character on the background, reduced to one soft rounded continuous silhouette and one defining feature: a two-tone kitten head with a pair of short, soft, blunt rounded ears. Show only the head, or the head with the very top of the shoulders.
Complexity: use only 4–7 large basic shapes and at most two broad internal color regions. The head is warm cream; the right ear and a soft rounded patch around the right eye are one continuous tangerine orange region. The face is two short vertical pill-shaped eyes and one tiny round nose dot below and between them; no mouth line, whiskers, eyebrows, or other facial features. Remove every nonessential line, outline, anatomical detail, fur texture, and decoration. Keep the character readable at 32 × 32.
Color behavior: use exactly three semantic colors in the complete image: warm cream (#FFF1DC) and tangerine orange (#F28A3C) for the kitten, plus the soft teal (#BFE3E0) background. The eyes and nose dot are tangerine orange; the eye inside the orange patch is warm cream. Keep the IP, facial marks, and background clearly separated.
Composition: keep the mascot upright, emerging from the lower-right corner, filling 75–85% of the square, with both ears fully visible and uncropped.
Style: make simplification, cuteness, and lovable baby-like appeal the strongest qualities. Use large soft forms, compact proportions, a big round head, soft cheeks, widely spaced simple eyes, thick rounded contours, and an ultra-clean graphic treatment. Prefer one clear shape over several explanatory details. Add an extremely, extremely subtle, almost imperceptible sense of depth through a barely-there neo-skeuomorphic treatment.
Finish: show only the character on the full-canvas background, with clean surfaces and normal square outer corners.
Constraints: Use no text or watermark. Add no borders, frames, cards, rounded tiles, or presentation masks. Include one character only, with no extra subjects, objects, or scenery. Use no pointed ear tips, sharp tips, whiskers, fragile lines, thin smiles, unnecessary outlines, tiny details, or decorative marks. Add no photorealistic material, fur rendering, dramatic bevel, glossy hotspot, deep occlusion, extrusion, strong three-dimensional rendering, or external cast shadow. Keep the background solid and uniform, with no texture, vignette, or lighting variation.
```

## C4

```text
Create one complete full-bleed 1:1 square image.
Background: fill the entire square with solid butter yellow (#F8D97A). Keep butter yellow (#F8D97A) clearly visible in all four square corners and every open area surrounding the character.
Subject: place one extremely simplified, cute, endearing kitten IP character on the background, reduced to one soft rounded continuous silhouette and one defining feature: a two-tone kitten head with a pair of short, soft, blunt rounded ears. Show only the head, or the head with the very top of the shoulders.
Complexity: use only 4–7 large basic shapes and at most two broad internal color regions. The head is charcoal; the left ear and a soft rounded patch over the lower left cheek and muzzle are one continuous warm cream region. The face is two short vertical pill-shaped eyes and one tiny round nose dot below and between them; no mouth line, whiskers, eyebrows, or other facial features. Remove every nonessential line, outline, anatomical detail, fur texture, and decoration. Keep the character readable at 32 × 32.
Color behavior: use exactly three semantic colors in the complete image: charcoal (#2E2B3A) and warm cream (#FFE9B8) for the kitten, plus the butter yellow (#F8D97A) background. The eyes and nose dot are warm cream on the charcoal areas and charcoal on the cream area. Keep the IP, facial marks, and background clearly separated.
Composition: keep the mascot upright, emerging from the lower-right corner, filling 75–85% of the square, with both ears fully visible and uncropped.
Style: make simplification, cuteness, and lovable baby-like appeal the strongest qualities. Use large soft forms, compact proportions, a big round head, soft cheeks, widely spaced simple eyes, thick rounded contours, and an ultra-clean graphic treatment. Prefer one clear shape over several explanatory details. Add an extremely, extremely subtle, almost imperceptible sense of depth through a barely-there neo-skeuomorphic treatment.
Finish: show only the character on the full-canvas background, with clean surfaces and normal square outer corners.
Constraints: Use no text or watermark. Add no borders, frames, cards, rounded tiles, or presentation masks. Include one character only, with no extra subjects, objects, or scenery. Use no pointed ear tips, sharp tips, whiskers, fragile lines, thin smiles, unnecessary outlines, tiny details, or decorative marks. Add no photorealistic material, fur rendering, dramatic bevel, glossy hotspot, deep occlusion, extrusion, strong three-dimensional rendering, or external cast shadow. Keep the background solid and uniform, with no texture, vignette, or lighting variation.
```

## C5

```text
Create one complete full-bleed 1:1 square image.
Background: fill the entire square with solid pale lemon (#FFF3B8). Keep pale lemon (#FFF3B8) clearly visible in all four square corners and every open area surrounding the character.
Subject: place one extremely simplified, cute, endearing kitten IP character on the background, reduced to one soft rounded continuous silhouette and one defining feature: a two-tone kitten head with a pair of short, soft, blunt rounded ears. Show only the head, or the head with the very top of the shoulders.
Complexity: use only 4–7 large basic shapes and at most two broad internal color regions. The head is porcelain white; the right ear and a soft rounded patch over the upper right of the face, around the right eye, are one continuous cobalt blue region. The face is two short vertical pill-shaped eyes and one tiny round nose dot below and between them; no mouth line, whiskers, eyebrows, or other facial features. Remove every nonessential line, outline, anatomical detail, fur texture, and decoration. Keep the character readable at 32 × 32.
Color behavior: use exactly three semantic colors in the complete image: porcelain white (#F7F3EA) and cobalt blue (#2F5BD3) for the kitten, plus the pale lemon (#FFF3B8) background. The eyes and nose dot are cobalt blue; the eye inside the cobalt patch is porcelain white. Keep the IP, facial marks, and background clearly separated.
Composition: keep the mascot upright, emerging from the lower-left corner, filling 75–85% of the square, with both ears fully visible and uncropped.
Style: make simplification, cuteness, and lovable baby-like appeal the strongest qualities. Use large soft forms, compact proportions, a big round head, soft cheeks, widely spaced simple eyes, thick rounded contours, and an ultra-clean graphic treatment. Prefer one clear shape over several explanatory details. Add an extremely, extremely subtle, almost imperceptible sense of depth through a barely-there neo-skeuomorphic treatment.
Finish: show only the character on the full-canvas background, with clean surfaces and normal square outer corners.
Constraints: Use no text or watermark. Add no borders, frames, cards, rounded tiles, or presentation masks. Include one character only, with no extra subjects, objects, or scenery. Use no pointed ear tips, sharp tips, whiskers, fragile lines, thin smiles, unnecessary outlines, tiny details, or decorative marks. Add no photorealistic material, fur rendering, dramatic bevel, glossy hotspot, deep occlusion, extrusion, strong three-dimensional rendering, or external cast shadow. Keep the background solid and uniform, with no texture, vignette, or lighting variation.
```

## C6

```text
Create one complete full-bleed 1:1 square image.
Background: fill the entire square with solid pale lavender (#E6DEFF). Keep pale lavender (#E6DEFF) clearly visible in all four square corners and every open area surrounding the character.
Subject: place one extremely simplified, cute, endearing kitten IP character on the background, reduced to one soft rounded continuous silhouette and one defining feature: a two-tone kitten head with a pair of short, soft, blunt rounded ears. Show only the head, or the head with the very top of the shoulders.
Complexity: use only 4–7 large basic shapes and at most two broad internal color regions. The head is split cleanly down the vertical middle into two halves: the left half, including the left ear, is deep teal, and the right half, including the right ear, is fresh mint, like one kitten made of two colors. The face is two short vertical pill-shaped eyes and one tiny round nose dot below and between them; no mouth line, whiskers, eyebrows, or other facial features. Remove every nonessential line, outline, anatomical detail, fur texture, and decoration. Keep the character readable at 32 × 32.
Color behavior: use exactly three semantic colors in the complete image: fresh mint (#8FD8B8) and deep teal (#1F5C57) for the kitten, plus the pale lavender (#E6DEFF) background. Each eye takes the opposite color of its half: the eye on the teal half is mint, the eye on the mint half is deep teal; the nose dot sits on the center split. Keep the IP, facial marks, and background clearly separated.
Composition: keep the mascot upright, emerging from the lower-left corner, filling 75–85% of the square, with both ears fully visible and uncropped.
Style: make simplification, cuteness, and lovable baby-like appeal the strongest qualities. Use large soft forms, compact proportions, a big round head, soft cheeks, widely spaced simple eyes, thick rounded contours, and an ultra-clean graphic treatment. Prefer one clear shape over several explanatory details. Add an extremely, extremely subtle, almost imperceptible sense of depth through a barely-there neo-skeuomorphic treatment.
Finish: show only the character on the full-canvas background, with clean surfaces and normal square outer corners.
Constraints: Use no text or watermark. Add no borders, frames, cards, rounded tiles, or presentation masks. Include one character only, with no extra subjects, objects, or scenery. Use no pointed ear tips, sharp tips, whiskers, fragile lines, thin smiles, unnecessary outlines, tiny details, or decorative marks. Add no photorealistic material, fur rendering, dramatic bevel, glossy hotspot, deep occlusion, extrusion, strong three-dimensional rendering, or external cast shadow. Keep the background solid and uniform, with no texture, vignette, or lighting variation.
```
