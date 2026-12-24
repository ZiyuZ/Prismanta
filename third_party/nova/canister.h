/* Adapted from NOVA (c) 2026 frxncyyy and contributors. See LICENSE and README.md. */
#pragma once
/* Draw at (x,y) into a width x height premultiplied RGBA surface. Caller
 * serializes access. Large = 172x196, small = 65x75. Returns 1 for a named
 * film, 0 for the generic card label, -1 for invalid geometry. */
int pm_film_draw(const char *record, unsigned char *rgba, int width, int height, int x, int y, int large);
/* Same canvas coordinates, with storage only for [first, end) rows. */
int pm_film_draw_rows(const char *record, unsigned char *rgba, int width, int height,
                      int x, int y, int large, int first, int end);
/* Compact shelf icon in the small canvas, leaving space below for two lines. */
int pm_film_draw_shelf_rows(const char *record, unsigned char *rgba, int width, int height,
                            int x, int y, int first, int end);
