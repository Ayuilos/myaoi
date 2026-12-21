"""Original CC0 beat-locked soundtracks for Myaoi v0.3.1 teaser (7.20s @ 48kHz).
Presets (100% CC0 / attribution-free):
  --preset rhodes  (default) Warm Rhodes electric piano + wool-felt breathing bed (Gmaj9 -> Em9 -> Dmaj9)
  --preset felted  Warm rosewood marimba + soft log-drum single-chord pulse (1:1 reference restraint)
  --preset synth   Apple / Linear modern analog-felt poly-synth pulse + subordinate diminuendo overtones
"""
import argparse
import os
import sys
import numpy as np
import soundfile as sf

LIB = os.environ.get("LIB", "/Users/chenxiansheng/lemo-opuscar")
sys.path.insert(0, LIB)

from core.audio import sampler as S
from core.audio.sfx import SR, add, bp, hp, limit, lp, norm

DUR = 7.20

# Shared decelerating cut schedule (0ms synced to timeline.mjs CUTS)
MAIN_CUTS = [
    # Act II (4-beat verb staccato, 0.133s step)
    (0.600, 0.94, 0.082, 1950.0),
    (0.733, 0.92, 0.082, 1850.0),
    (0.867, 0.95, 0.082, 1950.0),
    (1.000, 0.93, 0.082, 1880.0),
    # Act III (0.133s -> 0.167s -> 0.200s)
    (1.133, 0.90, 0.084, 1820.0),
    (1.267, 0.89, 0.086, 1780.0),
    (1.433, 0.91, 0.088, 1820.0),
    (1.600, 0.90, 0.090, 1820.0),
    (1.800, 0.88, 0.090, 1760.0),
    (2.000, 0.90, 0.090, 1820.0),
    (2.200, 0.91, 0.090, 1860.0),
    # Act IV (0.267s -> 0.300s -> 0.433s — wide breathing air between hits)
    (2.400, 0.93, 0.092, 1860.0),
    (2.667, 0.91, 0.092, 1820.0),
    (2.933, 0.86, 0.098, 1620.0),  # breather frame
    (3.233, 0.91, 0.092, 1840.0),
    (3.533, 0.92, 0.092, 1820.0),
    (3.967, 0.92, 0.094, 1800.0),
    # Act V (0.433s -> 0.500s -> natural settle before 5.98s silence)
    (4.400, 0.94, 0.094, 1880.0),
    (4.833, 0.93, 0.094, 1850.0),
    (5.333, 0.92, 0.094, 1820.0),
    (5.680, 0.78, 0.072, 1520.0),
]

# Unbroken decelerating schedule continuing seamlessly through Cut 30 (5.867s) and resting resolve (6.433s)
CONTINUOUS_CUTS = MAIN_CUTS[:-1] + [
    (5.867, 0.78, 0.118, 1680.0),  # +0.534s: dark finale arrival, glowing through Myaoi slide-out
    (6.433, 0.46, 0.195, 1380.0),  # +0.566s: gentle resting pulse decaying naturally into 7.18s
]


# ── PRESET 1: felted (approved default) ───────────────────────────────────────
def make_felted_pulse(rng, dur=0.28, tau=0.085, cutoff=1850.0, detune_cents=0.0):
    """Warm, tactile hollow-rosewood felted triad hit (centroid ~450-650 Hz)."""
    n = int(round(dur * SR))
    t = np.arange(n, dtype=np.float64) / SR
    ratio = 2.0 ** (detune_cents / 1200.0)

    voices = [
        ("E4", 1.00, 329.63),
        ("G4", 0.72, 392.00),
        ("B4", 0.68, 493.88),
        ("B3", 0.14, 246.94),
    ]
    mar = np.zeros(n, dtype=np.float64)
    modal = np.zeros(n, dtype=np.float64)

    for note_name, amp, f0 in voices:
        samp = S.note("marimba", note_name, dur=dur * 0.85, vel=0.58, release=0.08)
        m_len = min(n, len(samp))
        mar[:m_len] += samp[:m_len] * amp

        f = f0 * ratio
        ph1 = rng.uniform(0, 0.35)
        modal += amp * (
            np.sin(2.0 * np.pi * f * t + ph1) * np.exp(-t / tau)
            + 0.22 * np.sin(2.0 * np.pi * (2.0 * f) * t) * np.exp(-t / (tau * 0.34))
        )

    knock = S.hit("log_drum", int(rng.integers(0, 3)), vel=0.45, dur=0.06)
    k_buf = np.zeros(n, dtype=np.float64)
    k_len = min(n, len(knock))
    k_buf[:k_len] = knock[:k_len]
    k_buf = lp(k_buf, 1500.0, o=2)

    sig = norm(mar) * 0.78 + norm(modal) * 0.26 + norm(k_buf) * 0.24
    att = int(round(0.0025 * SR))
    env = np.exp(-t / tau)
    env[:att] *= 0.5 * (1.0 - np.cos(np.pi * np.arange(att) / att))
    fade = int(round(0.025 * SR))
    env[-fade:] *= np.linspace(1.0, 0.0, fade)

    sig = lp(sig * env, cutoff, o=2)
    sig = hp(sig, 95.0, o=2)
    return norm(sig).astype(np.float32)


def make_organic_pop():
    """Subtle, dry organic bubble/droplet pop (~90ms, no chime)."""
    d = 0.090
    n = int(round(d * SR))
    t = np.arange(n, dtype=np.float64) / SR

    f_low = 155.0 - 40.0 * (t / d)
    body = np.sin(2.0 * np.pi * np.cumsum(f_low) / SR) * np.exp(-t / 0.017)

    f_drop = 700.0 + 380.0 * np.minimum(1.0, t / 0.038)
    drop = np.sin(2.0 * np.pi * np.cumsum(f_drop) / SR) * np.exp(-t / 0.020)

    att = int(round(0.002 * SR))
    sig = body * 0.52 + drop * 0.68
    sig[:att] *= np.linspace(0.0, 1.0, att)
    sig = lp(sig, 1800.0, o=2)
    sig = hp(sig, 85.0, o=2)
    fade = int(round(0.015 * SR))
    sig[-fade:] *= np.linspace(1.0, 0.0, fade)
    return norm(sig).astype(np.float32)


def build_felted():
    S.seed(42)
    rng = np.random.default_rng(19)
    n_total = int(round(DUR * SR))
    pulse_bus = np.zeros((n_total, 2), dtype=np.float32)

    for k in range(9):
        t = k * (0.600 / 9.0)
        gain = 0.50 + (k / 8.0) * 0.40
        pan = -0.09 + (k / 8.0) * 0.18
        hit = make_felted_pulse(rng, dur=0.16, tau=0.062, cutoff=1750.0 + k * 25.0, detune_cents=rng.uniform(-2.5, 2.5))
        add(pulse_bus, hit, t, gain=gain * 0.72, pan=pan)

    for idx, (t, gain, tau, cutoff) in enumerate(MAIN_CUTS):
        pan = -0.08 if idx % 2 == 0 else 0.08
        hit = make_felted_pulse(rng, dur=0.28, tau=tau, cutoff=cutoff, detune_cents=rng.uniform(-2.0, 2.0))
        add(pulse_bus, hit, t, gain=gain * 0.74, pan=pan)

    pulse_bus = S.room(pulse_bus, size=0.20, mix=0.07, predelay=0.010, damp=0.72)
    pulse_bus[:, 0] = lp(pulse_bus[:, 0], 2400.0, o=2)
    pulse_bus[:, 1] = lp(pulse_bus[:, 1], 2400.0, o=2)

    f0, f1 = int(round(5.920 * SR)), int(round(6.000 * SR))
    pulse_bus[f0:f1] *= np.linspace(1.0, 0.0, f1 - f0)[:, None]
    pulse_bus[f1:] = 0.0

    pop_bus = np.zeros((n_total, 2), dtype=np.float32)
    add(pop_bus, make_organic_pop(), 6.020, gain=0.26, pan=0.0)
    return pulse_bus + pop_bus


# ── PRESET 2: synth (Apple / Linear modern analog-felt poly-synth pulse) ──────
def _warm_osc(f, t, ph=0.0):
    """Band-limited warm triangle + soft 2nd/3rd/4th analog harmonics (Prophet/J-60 style)."""
    w = 2.0 * np.pi * f * t + ph
    return (
        1.00 * np.sin(w)
        + 0.34 * np.sin(2.0 * w)
        + 0.16 * np.sin(3.0 * w)
        + 0.07 * np.sin(4.0 * w)
        + 0.03 * np.sin(5.0 * w)
    )


def make_linear_synth_pulse(rng, dur=0.30, tau=0.095, bright=1.0, stereo_spread=1.0):
    """Warm analog low-passed Dmaj9/F#m7 poly-synth pluck with dual-filter envelope."""
    n = int(round(dur * SR))
    t = np.arange(n, dtype=np.float64) / SR

    # Modern suspended fifths-and-ninths cluster (D3, A3, E4, F#4, A4)
    voices = [
        (146.83, 0.52),
        (220.00, 0.72),
        (329.63, 1.00),
        (369.99, 0.68),
        (440.00, 0.56),
    ]
    out = np.zeros((n, 2), dtype=np.float64)
    for f0, amp in voices:
        # Subtle L/R analog chorus detune (+/- 4.5 cents)
        d_l = 2.0 ** ((-4.5 * stereo_spread + rng.uniform(-1.0, 1.0)) / 1200.0)
        d_r = 2.0 ** ((+4.5 * stereo_spread + rng.uniform(-1.0, 1.0)) / 1200.0)
        ph = rng.uniform(0.0, 2.0 * np.pi)
        out[:, 0] += amp * _warm_osc(f0 * d_l, t, ph)
        out[:, 1] += amp * _warm_osc(f0 * d_r, t, ph + 0.18)

    # Dynamic two-layer filter envelope: brighter transient layer decaying fast + warm body layer
    att = int(round(0.003 * SR))
    env_body = np.exp(-t / tau)
    env_top = np.exp(-t / (tau * 0.38))
    ramp = 0.5 * (1.0 - np.cos(np.pi * np.arange(att) / att))
    env_body[:att] *= ramp
    env_top[:att] *= ramp
    fade = int(round(0.028 * SR))
    tail_f = np.linspace(1.0, 0.0, fade)
    env_body[-fade:] *= tail_f
    env_top[-fade:] *= tail_f

    # Subtle tactile sub-thump on onset
    sub = np.sin(2.0 * np.pi * 110.0 * t) * np.exp(-t / 0.024)
    sub[:att] *= ramp

    res = np.zeros((n, 2), dtype=np.float64)
    for ch in range(2):
        body = lp(out[:, ch], 520.0 * bright, o=3) * env_body
        top = lp(out[:, ch], 1450.0 * bright, o=3) * env_top * 0.42
        sig = hp(body + top + sub * 0.22, 65.0, o=2)
        res[:, ch] = sig

    pk = np.max(np.abs(res))
    if pk > 0:
        res /= pk
    return res.astype(np.float32)


def make_harmonic_overtone(freqs, rng, dur=1.60, tau=0.52):
    """Non-percussive sympathetic stereo overtone blooming smoothly out of the main pulse into a long diminuendo."""
    n = int(round(dur * SR))
    t = np.arange(n, dtype=np.float64) / SR
    out = np.zeros((n, 2), dtype=np.float64)

    for item in freqs:
        f0, amp = item if isinstance(item, tuple) else (item, 1.0)
        ph = rng.uniform(0.0, 2.0 * np.pi)
        dl = 2.0 ** (-3.5 / 1200.0)
        dr = 2.0 ** (+3.5 / 1200.0)
        for ch, d in ((0, dl), (1, dr)):
            f = f0 * d
            w = 2.0 * np.pi * f * t + ph + (0.14 if ch else 0.0)
            sig = (
                1.00 * np.sin(w) * np.exp(-t / tau)
                + 0.16 * np.sin(2.0 * w) * np.exp(-t / (tau * 0.50))
                + 0.10 * np.sin(0.5 * w) * np.exp(-t / (tau * 1.05))
            )
            out[:, ch] += amp * sig

    # Slow 28ms raised-cosine bloom so the overtone never introduces a second rhythmic attack
    att = int(round(0.028 * SR))
    ramp = 0.5 * (1.0 - np.cos(np.pi * np.arange(att) / att))
    out[:att] *= ramp[:, None]

    fade = int(round(min(0.22, dur * 0.25) * SR))
    if fade > 0:
        out[-fade:] *= np.linspace(1.0, 0.0, fade)[:, None]

    for ch in range(2):
        out[:, ch] = hp(lp(out[:, ch], 2400.0, o=2), 220.0, o=2)
    pk = np.max(np.abs(out))
    if pk > 0:
        out /= pk
    return out.astype(np.float32)


def add_stereo(buf, x, at, gain=1.0):
    s = int(round(at * SR))
    if s >= len(buf) or s + len(x) <= 0:
        return
    if s < 0:
        x = x[-s:]
        s = 0
    e = min(len(buf), s + len(x))
    buf[s:e] += x[: e - s] * gain


def build_synth():
    S.seed(42)
    rng = np.random.default_rng(77)
    n_total = int(round(DUR * SR))
    pulse_bus = np.zeros((n_total, 2), dtype=np.float32)
    overtone_bus = np.zeros((n_total, 2), dtype=np.float32)

    # Act I rapid roll (0.000s-0.533s)
    for k in range(9):
        t = k * (0.600 / 9.0)
        gain = (0.48 + (k / 8.0) * 0.42) * 0.74
        hit = make_linear_synth_pulse(rng, dur=0.18, tau=0.062, bright=0.88 + k * 0.022)
        add_stereo(pulse_bus, hit, t, gain=gain)

    # Acts II-VI unbroken decelerating pulses — sole rhythm engine through 5.867s and 6.433s
    for t, gain, tau, cutoff in CONTINUOUS_CUTS:
        br = cutoff / 1850.0
        dur = 0.72 if t >= 6.40 else (0.52 if t >= 5.80 else 0.34)
        hit = make_linear_synth_pulse(rng, dur=dur, tau=tau * 1.15, bright=br)
        add_stereo(pulse_bus, hit, t, gain=gain * 0.78)

    # Sparse, subordinate sympathetic harmonic overtones blooming invisibly from chapter anchors into long diminuendos
    overtone_cues = [
        (0.600, [(440.00, 0.90), (659.25, 0.80)], 1.80, 0.55, 0.15),  # Act II open (Translate)
        (1.800, [(659.25, 0.80), (880.00, 1.00)], 1.65, 0.50, 0.17),  # Cut 18 Speech Wave
        (2.933, [(739.99, 0.85), (880.00, 0.95)], 2.20, 0.68, 0.18),  # Cut 23 Gradient Breather
        (4.400, [(659.25, 0.90), (880.00, 0.75)], 1.60, 0.50, 0.15),  # Act V Marquee entry
        (5.867, [(440.00, 0.95), (659.25, 0.80)], 1.30, 0.42, 0.14),  # Act VI Dark Finale resolve
    ]
    for t, freqs, dur, tau, gain in overtone_cues:
        ov = make_harmonic_overtone(freqs, rng, dur=dur, tau=tau)
        add_stereo(overtone_bus, ov, t, gain=gain)

    # Subtle low-passed airy breath under Cut 23 (2.933s-3.233s gradient breather)
    d_air = 0.36
    ta = np.arange(int(round(d_air * SR)), dtype=np.float64) / SR
    air = bp(rng.standard_normal(len(ta)), 240.0, 820.0, o=2) * (np.sin(np.pi * ta / d_air) ** 2)
    add(overtone_bus, norm(air).astype(np.float32), 2.910, gain=0.09, pan=0.0)

    pulse_bus = S.room(pulse_bus, size=0.28, mix=0.11, predelay=0.012, damp=0.66)
    pulse_bus[:, 0] = lp(pulse_bus[:, 0], 2200.0, o=2)
    pulse_bus[:, 1] = lp(pulse_bus[:, 1], 2200.0, o=2)

    overtone_bus = S.room(overtone_bus, size=0.44, mix=0.24, predelay=0.016, damp=0.55)
    overtone_bus[:, 0] = lp(overtone_bus[:, 0], 2600.0, o=2)
    overtone_bus[:, 1] = lp(overtone_bus[:, 1], 2600.0, o=2)

    mix = pulse_bus + overtone_bus
    # Smooth natural 260ms cosine tail melting cleanly past -60 dB before 7.18s
    tail_n = int(round(0.260 * SR))
    mix[-tail_n:] *= (0.5 * (1.0 + np.cos(np.pi * np.linspace(0.0, 1.0, tail_n))))[:, None] ** 1.3
    return mix


# ── PRESET 3: rhodes (Warm Rhodes + wool-felt two-chord breathing bed) ────────
def make_rhodes_note(f0, dur, tau=1.6, tine=0.18, ph=0.0):
    """Warm Rhodes electric piano tine + bell + soft asymmetric tube warmth."""
    n = int(round(dur * SR))
    t = np.arange(n, dtype=np.float64) / SR
    w = 2.0 * np.pi * f0 * t + ph

    fund = np.sin(w) * np.exp(-t / tau)
    h2 = 0.22 * np.sin(2.0 * w) * np.exp(-t / (tau * 0.48))
    h3 = 0.07 * np.sin(3.0 * w) * np.exp(-t / (tau * 0.26))
    # Subtle Rhodes metallic tine ping decaying very quickly
    bell = tine * np.sin(2.0 * np.pi * (f0 * 4.0) * t) * np.exp(-t / 0.045)

    sig = np.tanh((fund + h2 + h3 + bell) * 1.15)
    att = int(round(0.005 * SR))
    sig[:att] *= 0.5 * (1.0 - np.cos(np.pi * np.arange(att) / att))
    fade = int(round(0.040 * SR))
    if fade < n:
        sig[-fade:] *= np.linspace(1.0, 0.0, fade)
    return sig


def make_rhodes_bed(freqs, dur, rng, trem_hz=2.8):
    """Warm stereo breathing Rhodes + soft CC0 vibraphone pad chord."""
    n = int(round(dur * SR))
    t = np.arange(n, dtype=np.float64) / SR
    stereo = np.zeros((n, 2), dtype=np.float64)

    for idx, (f0, amp) in enumerate(freqs):
        ph = rng.uniform(0.0, 2.0 * np.pi)
        note = make_rhodes_note(f0, dur, tau=2.4, tine=0.08, ph=ph)
        pan = -0.32 + (idx / max(1, len(freqs) - 1)) * 0.64
        l_g = np.cos((pan + 1.0) * np.pi / 4.0)
        r_g = np.sin((pan + 1.0) * np.pi / 4.0)
        stereo[:, 0] += note * amp * l_g
        stereo[:, 1] += note * amp * r_g

    # Gentle classic stereo Rhodes tremolo (out-of-phase L/R)
    trem_l = 1.0 - 0.14 * (0.5 + 0.5 * np.sin(2.0 * np.pi * trem_hz * t))
    trem_r = 1.0 - 0.14 * (0.5 + 0.5 * np.sin(2.0 * np.pi * trem_hz * t + np.pi))
    stereo[:, 0] *= trem_l
    stereo[:, 1] *= trem_r

    # Soft swell envelope
    att = int(round(0.18 * SR))
    rel = int(round(0.28 * SR))
    stereo[:att] *= np.linspace(0.0, 1.0, att)[:, None]
    stereo[-rel:] *= np.linspace(1.0, 0.0, rel)[:, None]

    for ch in range(2):
        stereo[:, ch] = hp(lp(stereo[:, ch], 1150.0, o=2), 75.0, o=2)
    pk = np.max(np.abs(stereo))
    if pk > 0:
        stereo /= pk
    return stereo.astype(np.float32)


def make_felt_rhodes_pulse(freqs, rng, dur=0.28, tau=0.095, cutoff=1350.0):
    """Soft wool-felt damped Rhodes + CC0 vibraphone chord touch for visual cuts."""
    n = int(round(dur * SR))
    t = np.arange(n, dtype=np.float64) / SR
    sig = np.zeros(n, dtype=np.float64)
    for f0, amp in freqs:
        sig += amp * make_rhodes_note(f0, dur, tau=tau, tine=0.14, ph=rng.uniform(0, 0.4))

    # Layer subtle soft CC0 vibraphone bar resonance
    vibe_note = "B4" if freqs[0][0] > 320 else "A4"
    vb = S.note("vibraphone", vibe_note, dur=dur * 0.7, vel=0.30, release=0.08)
    vlen = min(n, len(vb))
    sig[:vlen] += vb[:vlen] * 0.18

    # Soft wool-felt hammer thud
    thud = bp(rng.standard_normal(n), 150.0, 520.0, o=2) * np.exp(-t / 0.008)
    sig = norm(sig) * 0.90 + norm(thud) * 0.10

    env = np.exp(-t / tau)
    att = int(round(0.004 * SR))
    env[:att] *= 0.5 * (1.0 - np.cos(np.pi * np.arange(att) / att))
    fade = int(round(0.030 * SR))
    env[-fade:] *= np.linspace(1.0, 0.0, fade)

    sig = hp(lp(sig * env, cutoff, o=2), 90.0, o=2)
    return norm(sig).astype(np.float32)


def build_rhodes():
    S.seed(42)
    rng = np.random.default_rng(108)
    n_total = int(round(DUR * SR))
    bed_bus = np.zeros((n_total, 2), dtype=np.float32)
    pulse_bus = np.zeros((n_total, 2), dtype=np.float32)

    # Continuous warm Rhodes breathing cushion: Gmaj9 (0.00-3.15s) -> Em9 (2.90-6.08s) -> Dmaj9 resolve (5.82-7.18s)
    gmaj9_bed = [(196.00, 0.65), (293.66, 0.78), (369.99, 0.85), (440.00, 0.90), (493.88, 0.72)]
    em9_bed   = [(164.81, 0.65), (246.94, 0.78), (293.66, 0.85), (369.99, 0.88), (392.00, 0.76)]
    dmaj9_bed = [(146.83, 0.68), (220.00, 0.80), (277.18, 0.82), (329.63, 0.88), (369.99, 0.78)]
    add_stereo(bed_bus, make_rhodes_bed(gmaj9_bed, 3.18, rng, trem_hz=2.8), 0.000, gain=0.34)
    add_stereo(bed_bus, make_rhodes_bed(em9_bed,   3.18, rng, trem_hz=2.5), 2.900, gain=0.36)
    add_stereo(bed_bus, make_rhodes_bed(dmaj9_bed, 1.36, rng, trem_hz=2.2), 5.820, gain=0.33)

    # Chord voicings for gentle cut pulses matching the active harmony
    gmaj9_hit = [(293.66, 0.80), (369.99, 0.95), (440.00, 0.90), (493.88, 0.68)]
    em9_hit   = [(246.94, 0.78), (293.66, 0.95), (369.99, 0.90), (392.00, 0.75)]
    dmaj9_hit = [(220.00, 0.80), (277.18, 0.82), (329.63, 0.95), (369.99, 0.88)]

    # Soft opening roll tucked gracefully into the warm Gmaj9 cushion
    for k in range(9):
        t = k * (0.600 / 9.0)
        gain = (0.38 + (k / 8.0) * 0.42) * 0.56
        pan = -0.10 + (k / 8.0) * 0.20
        hit = make_felt_rhodes_pulse(gmaj9_hit, rng, dur=0.18, tau=0.068, cutoff=1250.0 + k * 20.0)
        add(pulse_bus, hit, t, gain=gain, pan=pan)

    # Unbroken decelerating wool-felt Rhodes pulses through 5.867s and final resting pulse at 6.433s
    for idx, (t, gain, tau, cutoff) in enumerate(CONTINUOUS_CUTS):
        if t < 2.930:
            chord = gmaj9_hit
        elif t < 5.850:
            chord = em9_hit
        else:
            chord = dmaj9_hit
        pan = -0.10 if idx % 2 == 0 else 0.10
        dur = 0.68 if t >= 6.40 else (0.50 if t >= 5.80 else 0.32)
        hit = make_felt_rhodes_pulse(chord, rng, dur=dur, tau=tau * 1.12, cutoff=min(cutoff, 1450.0))
        add(pulse_bus, hit, t, gain=gain * 0.60, pan=pan)

    bus = bed_bus + pulse_bus
    bus = S.room(bus, size=0.32, mix=0.14, predelay=0.014, damp=0.70)
    bus[:, 0] = lp(bus[:, 0], 1900.0, o=2)
    bus[:, 1] = lp(bus[:, 1], 1900.0, o=2)

    # Smooth natural 420ms cosine tail melting smoothly past -55 dB before 7.16s (zero abrupt choke!)
    tail_n = int(round(0.420 * SR))
    bus[-tail_n:] *= (0.5 * (1.0 + np.cos(np.pi * np.linspace(0.0, 1.0, tail_n))))[:, None] ** 1.4
    return bus


def main():
    parser = argparse.ArgumentParser(description="Synthesize Myaoi teaser soundtrack.")
    parser.add_argument("--preset", choices=["felted", "synth", "rhodes"], default="rhodes")
    parser.add_argument("--out", default=None, help="Output WAV path (default: out/mix.wav)")
    args = parser.parse_args()

    builders = {
        "felted": build_felted,
        "synth": build_synth,
        "rhodes": build_rhodes,
    }
    mix = builders[args.preset]()
    mix[:, 0] = limit(mix[:, 0], ceil=0.86)
    mix[:, 1] = limit(mix[:, 1], ceil=0.86)

    tail = int(round(0.040 * SR))
    mix[-tail:] *= np.linspace(1.0, 0.0, tail)[:, None]

    out_wav = args.out
    if not out_wav:
        out_dir = os.path.join(os.path.dirname(os.path.abspath(__file__)), "out")
        os.makedirs(out_dir, exist_ok=True)
        out_wav = os.path.join(out_dir, "mix.wav")
    else:
        os.makedirs(os.path.dirname(os.path.abspath(out_wav)), exist_ok=True)

    sf.write(out_wav, mix, SR, subtype="PCM_24")
    peak = float(np.max(np.abs(mix)))
    rms = float(np.sqrt(np.mean(mix ** 2)))
    print(f"wrote [{args.preset}] {out_wav} ({len(mix)/SR:.3f}s, peak={peak:.3f}, rms={rms:.4f})")


if __name__ == "__main__":
    main()
