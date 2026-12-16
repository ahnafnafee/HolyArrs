package releasename

import (
	"os"
	"slices"
	"strconv"
	"strings"
)

func readTags(r *Result, tags []string, flags map[string]bool, h Hints) {
	low := make([]string, len(tags))
	for i, t := range tags {
		low[i] = strings.ToLower(t)
	}
	line := " " + strings.Join(low, " ") + " "
	has := func(words ...string) bool {
		for _, w := range words {
			if slices.Contains(low, w) {
				return true
			}
		}
		return false
	}

	readQuality(r, low, flags)

	// Some trusted groups omit the source tag on their HD HEVC encodes.
	if r.Source.Conf == Unknown && r.Group.Conf == Sure &&
		r.Resolution.Conf == Sure && (r.Resolution.Value == 720 || r.Resolution.Value == 1080) &&
		r.Codec.Conf == Sure && r.Codec.Value == "h265" {
		groups := strings.SplitSeq(os.Getenv("HOLYARRS_WEBRIP_GROUPS"), ",")
		for group := range groups {
			if strings.EqualFold(strings.TrimSpace(group), r.Group.Value) {
				r.Source = likely("web_rip")
				break
			}
		}
	}

	// HDR. The words HolyArrs writes in a file name read back too, so a
	// Library it named keeps its quality. A written label is one word that
	// holds several kinds: DolbyVisionHDR10+, DolbyVisionHLG, HDR10HLG.
	var hdr []string
	if has("dv", "dovi", "dolbyvision", "dolbyvisionhdr10", "dolbyvisionhdr10+", "dolbyvisionhlg",
		"dolbyvisionhdr10hlg", "dolbyvisionhdr10+hlg") || strings.Contains(line, " dolby vision ") {
		hdr = append(hdr, "dv")
	}
	switch {
	case has("hdr10plus", "hdr10+", "dolbyvisionhdr10+", "dolbyvisionhdr10+hlg", "hdr10+hlg"):
		hdr = append(hdr, "hdr10plus")
	case has("hdr10", "hdr", "dolbyvisionhdr10", "dolbyvisionhdr10hlg", "hdr10hlg"):
		hdr = append(hdr, "hdr10")
	}
	if has("hlg", "dolbyvisionhlg", "dolbyvisionhdr10hlg", "dolbyvisionhdr10+hlg", "hdr10hlg", "hdr10+hlg") {
		hdr = append(hdr, "hlg")
	}
	if hdr != nil {
		r.HDR = sure(hdr)
	} else {
		r.HDR.Conf = Likely // no HDR words: SDR
	}

	// Languages. A newer language word before an ordinary word belongs to
	// an episode title or a subtitle note ("The Chinese Restaurant", "Thai Sub").
	// Toloka style: "2xUkr/Eng | Sub Ukr/Eng" lists audio languages joined
	// by "/" (a count in front), then subtitle languages after "Sub".
	var words []string // "eng|sub" reads like "eng | sub"
	for _, t := range tags {
		for j, p := range strings.Split(t, "|") {
			if j > 0 {
				words = append(words, "|")
			}
			if p != "" {
				words = append(words, p)
			}
		}
	}
	isSub := func(t string) bool {
		t = strings.ToLower(t)
		return t == "sub" || t == "subs" || t == "subbed" || t == "subtitle" || t == "subtitles" || t == "subtitled"
	}
	var langToks []string // original case: upper-case-only codes need it
	var subLangs []string // languages the name gives as subtitles
	for i, t := range words {
		if isSub(t) {
			if i > 0 && words[i-1] == "|" {
				break // Toloka: subtitle languages follow
			}
			// "ENG.SUBS", "Kor.Eng.Sub": the languages right before are
			// subtitles. Reading goes on after the sub word, like Sonarr.
			for len(langToks) > 0 && isLangWord(langToks[len(langToks)-1]) {
				lt := strings.ToLower(langToks[len(langToks)-1])
				if c, ok := langWords[lt]; ok {
					subLangs = append(subLangs, c)
				} else if c, ok := moreLangWords[lt]; ok {
					subLangs = append(subLangs, c)
				}
				langToks = langToks[:len(langToks)-1]
			}
			langToks = append(langToks, t) // keeps "Thai Sub 1080p" a note too
			continue
		}
		if t == "|" {
			continue
		}
		for _, p := range strings.Split(t, "/") {
			if m := reLangCount.FindStringSubmatch(p); m != nil {
				p = m[1]
			}
			langToks = append(langToks, p)
		}
	}
	lowToks := make([]string, len(langToks))
	for i, t := range langToks {
		lowToks[i] = strings.ToLower(t)
	}
	addLang := func(code string) {
		if !slices.Contains(r.Languages, code) {
			r.Languages = append(r.Languages, code)
		}
	}
	// Upper-case two-letter codes never count next to a sub word.
	bySub := func(i int) bool {
		return i > 0 && isSub(lowToks[i-1]) || i+1 < len(lowToks) && isSub(lowToks[i+1])
	}
	audio := make([]string, len(lowToks)) // the audio language each word names
	for i, t := range lowToks {
		code, ok := langWords[t]
		if !ok {
			code, ok = moreLangWords[t]
			ok = ok && (i+1 == len(lowToks) || !plainWord(lowToks[i+1]) || subTag(lowToks[i+1]))
			// "hun" also needs a tag before it, or one after when it comes
			// first, so "The.Hun.720p" stays a title.
			ok = ok && (t != "hun" || i > 0 && !plainWord(lowToks[i-1]) || i == 0 && i+1 < len(lowToks))
		}
		if !ok {
			code, ok = upperLangCodes[langToks[i]]
			ok = ok && !bySub(i)
		}
		if ok {
			audio[i] = code
		}
	}
	// EN and ES also count alone between tags, as Radarr reads them
	// ("2019.EN.1080p"), but not inside words ("LO.QUE.ES.1080p") or
	// after DTS ("DTS-ES" is a sound format).
	for i, t := range langToks {
		if t != "EN" && t != "ES" || bySub(i) || subList(langToks, i, isSub) {
			continue
		}
		prevOK := i == 0 || !plainWord(lowToks[i-1]) && lowToks[i-1] != "dts"
		nextOK := i+1 == len(lowToks) || !plainWord(lowToks[i+1])
		if prevOK && nextOK && len(lowToks) > 1 {
			audio[i] = listedLangCodes[t]
		}
	}
	// Listed codes spread out from those, in both directions.
	listed := func(i, from int) {
		if code, ok := listedLangCodes[langToks[i]]; ok && audio[from] != "" && !subList(langToks, i, isSub) {
			audio[i] = code
		}
	}
	for i := 1; i < len(audio); i++ {
		listed(i, i-1)
	}
	for i := len(audio) - 2; i >= 0; i-- {
		listed(i, i+1)
	}
	for _, code := range audio {
		if code != "" {
			addLang(code)
		}
	}
	// OmU / OmdU / OmeU (original with subtitles): the audio is the original
	// language, so German there is the subtitle, not the audio.
	if has("omu", "omdu", "omeu") {
		flags["original"] = true
		r.Languages = slices.DeleteFunc(r.Languages, func(c string) bool { return c == "de" })
		subLangs = append(subLangs, "de")
	}
	// ORIG / ORIGINAL: the original language is in the Release too.
	if has("orig", "original") {
		flags["original"] = true
	}
	// German only: ML adds the original language and English; DL (not
	// after WEB) adds the original language.
	if len(r.Languages) == 1 && r.Languages[0] == "de" {
		if has("ml") {
			flags["original"] = true
			addLang("en")
		}
		for i, t := range low {
			if t == "dl" && (i == 0 || low[i-1] != "web") {
				flags["original"] = true
			}
		}
	}
	if has("multi", "multi-audio", "multi-subs") {
		flags["multi"] = true
	}
	// The Source says what MULTi means there; Multi-Subs is about subtitles.
	if has("multi", "multi-audio") {
		for _, code := range h.MultiLanguages {
			addLang(code)
		}
		// The Source's list says what this MULTi holds, so its languages are known, not open.
		if len(h.MultiLanguages) > 0 {
			flags["multi_known"] = true
		}
	}
	// A name that shows no language carries what its Source says every
	// release there has (before the original-language fallback).
	if len(r.Languages) == 0 {
		for _, code := range h.NoLanguage {
			if slices.Contains(subLangs, code) {
				continue // "German.Subbed" on a German Source is not German audio
			}
			addLang(code)
		}
	}
	// DL is dual language, except after WEB, where it is the source ("WEB.DL").
	for i, t := range low {
		if t == "dual" || t == "dual-audio" || t == "dl" && (i == 0 || low[i-1] != "web") {
			flags["dual"] = true
		}
	}

	// Edition.
	for _, e := range editions {
		if strings.Contains(line, " "+e.words+" ") {
			r.Edition = append(r.Edition, e.name)
		}
	}

	// Fix number: PROPER or REPACK = 1, PROPER2 = 2.
	for _, t := range low {
		if m := reFix.FindStringSubmatch(t); m != nil {
			n := 1
			if m[2] != "" {
				n, _ = strconv.Atoi(m[2])
			}
			r.Fix = max(r.Fix, n)
		}
	}
	// REAL marks a fix of a fix ("PROPER.REAL"), so it counts one more.
	if has("real") {
		r.Fix++
	}

	// Flags.
	set := func(f string, words ...string) {
		if has(words...) {
			flags[f] = true
		}
	}
	set("three_d", "3d", "sbs", "hsbs", "ou", "hou")
	set("hardcoded_subs", "hc", "hardsub", "hardcoded", "korsub")
	set("sample", "sample")
	set("password_hint", "passworded", "password")
	set("packed", "rar", "rar5", "7z")
	set("extras", "featurette", "featurettes", "extras", "trailer")
	set("upscaled", "upscaled", "upscale", "aius", "uprez", "upsuhd", "upscaleduhd", "regrade", "regraded", "re-graded",
		"aienhanced", "aienhance", "aiupscaled", "aiupscale", "ai-enhanced", "ai-enhance", "ai-upscaled", "ai-upscale", "theupscaler")
	// Two-word tags, and a bare "AI" after the title on an HEVC encode:
	// AI upscalers tag their 4K work that way.
	for _, w := range []string{" ai enhanced ", " ai enhance ", " ai upscaled ", " ai upscale ", " the upscaler "} {
		if strings.Contains(line, w) {
			flags["upscaled"] = true
		}
	}
	if has("ai") && has("hevc", "x265", "h265") {
		flags["upscaled"] = true
	}
	set("audio_description", "ad", "ad-fr", "ad-en", "audiodescription", "audiodesc", "audiodescribed", "audio-description")
	if strings.Contains(line, " audio description ") {
		flags["audio_description"] = true
	}
	set("dubbed", "dubbed")
	set("internal", "internal")
	set("hybrid", "hybrid")
	_ = h
}
