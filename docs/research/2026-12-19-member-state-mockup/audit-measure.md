# Measurement audit, member-state mockup (Chromium via Playwright; scenes x 320/390/768/1280)

Ran all 16 scenes in day and night, at 320/390/768/1280, plus admin menus (`admin=1&menu=open` <640, `adminmenu=open` >=640) on albums, playlists, admin-page.

1. Menu items (150 measured, 30 at 320/390 each, 15 at 768/1280): height 44.00 on all. Text-box gaps 12.75 top / 13.92 bottom (diff 1.17). Spec says within 1 px: FAIL by 0.17 px (the Range box is the font's ascent/descent box, so this is font-metric asymmetry; was 8/19 before). padding-block 0, no wraps.
2. Trailing action centre vs first text line centre: +2.50 px on every row, every width (button centre is lower). Button boxes are 45 px, not 44 (45x45 icon at <448 px rows; 90.8x45 / 90.2x45 / 144.9x45 / 67.8x45 text buttons). Pass threshold 2 px: FAIL by 0.5 px. Rows with an open panel carry no action at all in albums scenes (act absent in albums-write/edit/admin-edit); playlists-who keeps its action.
3. Text column left = 88 px from the row's border edge (16 pad + 56 + 16 gap) = 72 from the padding edge. Open panel left: 88 px on wide rows (768, 1280; row 572 wide), right margin 16. Narrow (320/390): panel left 16, right gap 16, spans row. PASS. (COMPOSITION.md says "72 px (16 + 56 + 16)", which sums to 88: the doc's arithmetic is off, the build is consistent.)
4. Row heights (px), 390 / 1280: no-note album (The Skatalites) 105.2 / 85.2; two-line-note album (Culture) 150.5 / 130.5; playlist (Sunday dub) 107.3 / 87.3 (Kitchen ska 107.9 / 87.9). At 390 the meta line wraps to 2 lines (+20 px). At 320: 125.2 no note, 189.8 note, playlists 127.9-167.2.
5. Hit boxes under 44x44: only the admin search input: 395.1x41 (768, 1280), 283.1x41 (390), 220.4x41 (320), in albums-admin and albums-admin-edit. Checkboxes in playlists-who are 24x24 but their label is 44 high x full column wide: pass via label. Everything else >=44x44 (action buttons are 45).
6. Horizontal overflow at 320 and 390, all 16 scenes plus menu scenes: none (scrollWidth == innerWidth). PASS.
7. Wrapping: no menu item, button, .nav-place, or tab label wraps at any width (line count 1 everywhere). PASS.
8. Contrast (composited, WCAG): day opacity-80 on base-100 rgb(244,234,211) fg rgb(74,69,60) 7.95:1; on panel base-200 rgb(234,220,188) 7.32:1; night page rgb(28,25,22) 9.18:1; night panel rgb(36,32,28) 8.60:1. .menu-title day 6.80:1, night 8.23:1 (phone menu, 13px). Inactive .nav-place (1280) on neutral: day 9.13:1 (bg rgb(31,27,22)), night 9.39:1 (bg rgb(17,15,13)). All PASS 4.5:1.
9. playlists-who: choice group frame is 2 px solid; each cell has no border, a 1 px right and 1 px bottom hairline as box-shadow at 30% alpha. Chosen cells have the identical box-shadow string (no inset rule) and the 10% tint; PASS. Columns: 2 at >=768 (220 px each, frame 444 wide), 1 at 320/390. Checkbox 24x24, left offset 12 px inside its cell in both columns (and 1 column), cell height 44. PASS. Note: the last column's right hairline and last row's bottom hairline sit against the 2 px frame (cell right edge 888.3 = frame inner edge 888.3 at 1280), so those edges are 3 px thick; derived from coordinates, not pixel-sampled.

## Failures, priority order
1. Admin search input 41 px high (3 px short of 44) in albums-admin and albums-admin-edit at every width.
2. Row action centre is 2.5 px below the first line's centre on every row and the button is 45 px, not 44 (0.5 px over the 2 px tolerance).
3. Menu text gaps 12.75/13.92 (1.17 px apart, 0.17 over the 1 px tolerance); structural fix in place, residual is font metrics.
4. Hairlines doubling against the choice-group frame (3 px on the right column and bottom row), unverified by pixels.
5. Doc fix: COMPOSITION.md "72 px" indent is 88 px from the row edge.
6. Open albums rows drop their trailing action, so the row has no toggle beside the name while the panel is open (check intended).
