/* MC3231 video pipeline. Register and table locations from the G100D port:
 * https://github.com/SodaPromise/nova-on-g100d/tree/1c9d67d/developer/src
 * No high bitrate tables, thermal controls or nonvolatile storage. */
static bool creative_movie(void) {
    /* Stock shooting mode, not the recording flag. 054CC764 reads +0588
     * from the live settings base. 054BCBFE returns the resolved PASM code. */
    return *(const volatile uint8_t *)0x0865F3F8u == 0x0du;
}
static bool manual_movie_shutter(void) {
    const uint8_t mode = *(const volatile uint8_t *)0x084DEDF0u;
    return creative_movie() && (mode == 0x11u || mode == 0x12u);
}
static bool gate_compatible(void) {
    return !(*(const volatile uint16_t *)0x08662A3Cu & 0x200u) &&
           !*(const volatile uint8_t *)0x0865FA10u &&
           *(const volatile uint8_t *)0x08662A26u == 5u;
}

/* Keep the stock shutter path (including its current limits and rounding)
 * for stills, auto exposure, long exposures and mode transitions. */
extern uint32_t g100d_stock_lines(int32_t tv, const uint16_t *timing);
FW_THUMB_FN(uint32_t, fw_ns_to_lines, 0x1E39F4u, uint32_t, const uint16_t *);
static atomic_uint scan_ns;
static uint32_t scan_lines(int32_t tv, const uint16_t *timing) {
    const uint32_t ns = atomic_load(&scan_ns);
    if (!ns || tv < 0 || tv >= 2560 || !manual_movie_shutter())
        return g100d_stock_lines(tv,timing);
    const uint32_t frame = timing[2], margin = timing[7], minimum = timing[26];
    if (frame <= margin + minimum) return g100d_stock_lines(tv,timing);
    const uint32_t n = fw_ns_to_lines(ns,timing);
    return n < minimum ? minimum : n > frame-margin ? frame-margin : n;
}

typedef struct {
    uint32_t addr, before, after;
} video_field_t;

/* Live-view sensor modes 31/32 already exist. Construct mode 33 (23.98p)
 * from the 4:3 geometry and stock 24p timing, without editing either source. */
static _Alignas(64) uint16_t sensor24[0x3c/2], timing24[0x154/2];
static void prepare_gate(void) {
    static const uint8_t rates[] = {8,13,14,15,21,26,35,37,117,122,128,132};
    const volatile uint16_t *geometry = (const volatile uint16_t *)0x052910f8u;
    const volatile uint16_t *rate = (const volatile uint16_t *)0x05292e68u;
    const volatile uint16_t *sensor = (const volatile uint16_t *)0x052913a0u;
    for (unsigned i=0; i<sizeof(timing24)/2; ++i) timing24[i] = geometry[i];
    for (unsigned i=0; i<sizeof(rates); ++i) timing24[rates[i]] = rate[rates[i]];
    for (unsigned i=0; i<sizeof(sensor24)/2; ++i) sensor24[i] = sensor[i];
    sensor24[4]=826u;
    sensor24[5]=861u;
    sensor24[6]=4090u;
    sensor24[14]=(uint16_t)(uintptr_t)timing24;
    sensor24[15]=(uint16_t)((uintptr_t)timing24 >> 16);
    g100d_dcache_clean_range(timing24,sizeof(timing24));
    g100d_dcache_clean_range(sensor24,sizeof(sensor24));
}

/* Width is part of the table, independent of alignment. Some Thumb pairs
 * begin two bytes into a word. The final two changes select MP4 output. */
static const video_field_t gate_fields[] = {
    {0x0528cac0,65535,5}, {0x0528cd4c,65535,3}, {0x0528ce68,65535,0x40000024},
    {0x05293134,2398,2398}, {0x05293138,0x05293034,(uint32_t)(uintptr_t)sensor24},
    {0x05293130,13,5},
    {0x05036314,3,1}, {0x0503629c,3,1},
    {0x0528f204,3568,3968}, {0x0528f208,2676,2976},
    {0x0528f214,4128,3968}, {0x0528f218,2322,2976},
    {0x0528c5fc,35,31}, {0x0528c73c,36,32}, {0x0528c520,36,32},
    {0x0528c610,37,33}, {0x0528c598,37,33},
    {0x04c44790,0x0220f241,0x7280f640}, {0x04c44794,0x1112f640,0x31a0f640},
    {0x04c447b6,0x1112f640,0x31a0f640}, {0x04c447c4,0x3168f640,0x7130f640},
    /* Halfwords */
    {0x0528cb9a,65535,24}, {0x0528cc28,65535,2398},
    {0x04c444f2,0x4605,0x2500}, {0x04c44aaa,0x2001,0x2000},
    {0x04c44aae,0x2002,0x2000}, {0x04c44ab2,0x2000,0x2000},
    {0x04d5fa28,0x2814,0x280a}, {0x04d5fa2c,0x2815,0x280b}, {0x04d5fa30,0x2816,0x280c},
    {0x04e3344a,0x2079,0x2097}, {0x04e334a8,0x2078,0x2095}
};
static const video_field_t duration_fields[] = {
    {0x0583cbe2,0xde02f600,0xbf002000}, {0x05835ec6,0xda0cf449,0xbf002000},
    {0x05834c3a,0xdb52f44a,0xbf002000}, {0x05835434,0xdf55f449,0xbf002000}
};

typedef struct {
    const video_field_t *fields;
    unsigned count, words;
    uint8_t flag;
} video_set_t;

/* A warm restart can load a different build. Only the two pointers into
 * our old image can move. All other fields must still match exactly. */
static bool previous_video_target(const video_field_t *f, uint32_t value) {
    if (f->addr == 0x05293138u)
        return value >= G100D_BSS_START_ABI && value <= G100D_BSS_HARD_CAP-sizeof(sensor24) &&
               (value & 63u) == 0u;
    if (f->addr != 0x04c63b02u || (value & 0xd0000000u) != 0x90000000u) return false;
    uint32_t target;
    return decode_t2_bl_target((uint16_t)value,(uint16_t)((value>>16)|0x4000u),f->addr,&target) &&
           target >= G100D_LDR_BASE && target < G100D_BSS_START_ABI;
}
static bool video_set_matches(video_set_t set, bool enabled, bool warm) {
    for (unsigned i=0; i<set.count; ++i) {
        const video_field_t *f = set.fields+i;
        const uint32_t v = i<set.words ? read_site_word_aligned(f->addr) :
                           *(const volatile uint16_t *)(uintptr_t)f->addr;
        if (v != (enabled ? f->after : f->before) && !(warm && previous_video_target(f,v))) return false;
    }
    return true;
}
static void video_set_write(video_set_t set, bool enabled) {
    for (unsigned n=0; n<set.count; ++n) {
        const unsigned i = enabled ? n : set.count-1u-n;
        const video_field_t *f = set.fields+i;
        if (f->before == f->after) continue;
        const uint32_t value = enabled ? f->after : f->before;
        volatile uint16_t *p = (volatile uint16_t *)(uintptr_t)f->addr;
        if (i<set.words && !(f->addr&3u))
            *(volatile uint32_t *)(uintptr_t)f->addr = value;
        else {
            p[0] = (uint16_t)value;
            if (i<set.words) p[1] = (uint16_t)(value>>16);
        }
        g100d_dcache_clean_range((const void *)p,i<set.words ? 4u : 2u);
    }
}

/* Validate every changing group before touching the first one. On rejection
 * of a write, restore the entire previous combination in reverse order. */
static uint8_t video_live;
static bool video_change(uint8_t next, bool teardown) {
    uint16_t branch[2];
    if (!encode_t2_bl(0x04c63b02u,(uint32_t)(uintptr_t)scan_lines,branch)) return false;
    /* Tail branch preserves the caller's LR. */
    const video_field_t scan = {0x04c63b02u,0x460cb570u,
        (uint32_t)branch[0] | ((uint32_t)(branch[1]&0xbfffu)<<16)};
    const video_set_t sets[] = {
        {&scan,1,1,PM_VIDEO_SCAN}, {duration_fields,4,4,PM_VIDEO_EXTEND},
        {gate_fields,sizeof(gate_fields)/sizeof(gate_fields[0]),21,PM_VIDEO_GATE}
    };
    if (!teardown && (next & PM_VIDEO_GATE) && !(video_live & PM_VIDEO_GATE)) prepare_gate();
    const uint32_t irq = fw_irq_lock();
    bool ok = true;
    unsigned touched = 0;
    if (teardown) {
        /* Called before BSS initialization too. Recognize complete sets by
         * their live bytes, never by stale flags left in the application. */
        for (unsigned i=0; i<3; ++i) {
            if (video_set_matches(sets[i],true,true)) {
                video_set_write(sets[i],false);
                touched++;
                if (!video_set_matches(sets[i],false,false)) ok=false;
            }
        }
    } else {
        ok = !movie_recording() && !atomic_load(&photo_busy) && !atomic_load(&photo_pending);
        const unsigned change = next ^ video_live;
        for (unsigned i=0; ok && i<3; ++i)
            if (change & sets[i].flag) ok = video_set_matches(sets[i],(video_live & sets[i].flag)!=0u,false);
        for (unsigned i=0; ok && i<3; ++i) {
            if (!(change & sets[i].flag)) continue;
            const bool on = (next & sets[i].flag)!=0u;
            video_set_write(sets[i],on);
            touched |= 1u<<i;
            ok = video_set_matches(sets[i],on,false);
        }
        if (!ok) {
            for (unsigned i=3; i>0; --i)
                if (touched & (1u<<(i-1u))) video_set_write(sets[i-1],(video_live & sets[i-1].flag)!=0u);
        }
    }
    if (touched) g100d_icache_inv_all();
    if (ok) video_live = next;
    fw_irq_restore(irq);
    return ok;
}

static void scan_frequency(unsigned hz) {
    static unsigned current;
    if (current == hz) return;
    current = hz;
    /* 10^10 / tenths of a Hz, without a 64-bit division helper. */
    const uint32_t ns = hz ? (1000000000u/hz)*10u + (1000000000u%hz)*10u/hz : 0u;
    atomic_store(&scan_ns,ns);
}

static unsigned video_apply(pm_video_t options) {
    if (movie_recording() || atomic_load(&photo_busy) || atomic_load(&photo_pending)) return PM_VIDEO_BUSY;
    if ((options.flags & PM_VIDEO_GATE) && !gate_compatible()) return PM_VIDEO_FORMAT;
    if (options.frequency < 240u || options.frequency > 10000u) return PM_VIDEO_FAILED;
    const uint8_t next = options.flags & (PM_VIDEO_EXTEND|PM_VIDEO_GATE|PM_VIDEO_SCAN);
    if (next != video_live && !video_change(next,false)) return PM_VIDEO_FAILED;
    scan_frequency((next & PM_VIDEO_SCAN) ? options.frequency : 0u);
    return PM_VIDEO_OK;
}

static void video_start(void) {
    if (!g_app.library || !g_library.video.flags) return;
    unsigned result = video_apply(g_library.video);
    if (result == PM_VIDEO_FORMAT) {
        g_library.video.flags &= (uint8_t)~PM_VIDEO_GATE;
        result = video_apply(g_library.video);
        if (result == PM_VIDEO_OK) result = PM_VIDEO_FORMAT;
    }
    if (result == PM_VIDEO_BUSY || result == PM_VIDEO_FAILED)
        g_library.video.flags &= PM_VIDEO_SEPARATE;
    g_library.editing = g_library.video;
    prismanta_video_notice(&g_app,result);
}

static void video_poll(void) {
    if (!g_app.library || !g_library.video.flags || movie_recording() || atomic_load(&photo_busy) || atomic_load(&photo_pending)) return;
    if (g_library.video.flags & PM_VIDEO_SEPARATE) {
        const bool movie = creative_movie();
        if (movie != g_library.movie) {
            if (g_app.menu_open) g100d_ui_close(&g_events.input,&g_app);
            prismanta_video_mode(&g_app,movie);
        }
    }
    /* Preview frequency changes only after scan has been explicitly enabled. */
    if (video_live & PM_VIDEO_SCAN) {
        const bool preview = g_app.menu_open && !g_app.home && g_app.tab_index == PRISMANTA_TAB_PREFS &&
                             (g_library.editing.flags & PM_VIDEO_SCAN);
        scan_frequency(preview ? g_library.editing.frequency : g_library.video.frequency);
    }
    if ((video_live & PM_VIDEO_GATE) && !gate_compatible()) {
        pm_video_t safe = g_library.video;
        safe.flags &= (uint8_t)~PM_VIDEO_GATE;
        if (video_apply(safe) != PM_VIDEO_OK) return;
        g_library.video = safe;
        g_library.editing.flags &= (uint8_t)~PM_VIDEO_GATE;
        prismanta_video_notice(&g_app,PM_VIDEO_FORMAT);
    }
}
