// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package harmony

import (
	"math"

	"github.com/TotallyGamerJet/decaf"
)

// newString makes a Java string, or returns null for "" if nullEmpty.
func newString(t *decaf.Thread, s string, nullEmpty bool) (decaf.Value, error) {
	if s == "" && nullEmpty {
		return decaf.Value{}, nil
	}
	o, err := t.NewString(s)
	return decaf.Ref(o), err
}

// newStrings makes a Java String[] holding ss.
func newStrings(t *decaf.Thread, ss []string) (decaf.Value, error) {
	objs := make([]*decaf.Object, len(ss))
	for i, s := range ss {
		o, err := t.NewString(s)
		if err != nil {
			return decaf.Value{}, err
		}
		objs[i] = o
	}
	arr, err := newArrayOf(t, "[Ljava/lang/String;", objs)
	return decaf.Ref(arr), err
}

// The kinds of locale code Locale's natives take.
const (
	codeLanguage = iota
	codeCountry
	codeVariant
)

// registerLocales provides the natives of java.util.Locale, Currency and
// Calendar, from ICU4J's data (tables.go). Display names are English
// whatever the display locale.
func (l *library) registerLocales(reg func(class, name, desc string, fn decaf.NativeFunc)) {
	const locale = "java/util/Locale"
	// displayName(kind, code): the English name of a code, or null.
	reg(locale, "displayName", "(ILjava/lang/String;)Ljava/lang/String;", func(t *decaf.Thread, a []decaf.Value) (decaf.Value, error) {
		code := t.VM().GoString(a[1].Ref())
		var name string
		switch a[0].Int() {
		case codeLanguage:
			name = languageNames[code]
		case codeCountry:
			name = countryNames[code]
		case codeVariant:
			name = variantNames[code]
		}
		return newString(t, name, true)
	})
	// iso3(kind, code): the three-letter code of a two-letter one, or null.
	reg(locale, "iso3", "(ILjava/lang/String;)Ljava/lang/String;", func(t *decaf.Thread, a []decaf.Value) (decaf.Value, error) {
		code := t.VM().GoString(a[1].Ref())
		var c3 string
		switch a[0].Int() {
		case codeLanguage:
			c3 = iso3Languages[code]
		case codeCountry:
			c3 = iso3Countries[code]
		}
		return newString(t, c3, true)
	})
	reg(locale, "isoCodes", "(I)[Ljava/lang/String;", func(t *decaf.Thread, a []decaf.Value) (decaf.Value, error) {
		if a[0].Int() == codeLanguage {
			return newStrings(t, isoLanguages[:])
		}
		return newStrings(t, isoCountries[:])
	})
	// available(): the available locales as language_country_variant.
	reg(locale, "available", "()[Ljava/lang/String;", func(t *decaf.Thread, a []decaf.Value) (decaf.Value, error) {
		return newStrings(t, availableLocales[:])
	})

	const currency = "java/util/Currency"
	// digits(code): the default fraction digits of a currency, or
	// Integer.MIN_VALUE if the code is unknown.
	reg(currency, "digits", "(Ljava/lang/String;)I", func(t *decaf.Thread, a []decaf.Value) (decaf.Value, error) {
		d, ok := currencyDigits[t.VM().GoString(a[0].Ref())]
		if !ok {
			return decaf.Int(math.MinInt32), nil
		}
		return decaf.Int(int32(d)), nil
	})
	reg(currency, "countryCurrency", "(Ljava/lang/String;)Ljava/lang/String;", func(t *decaf.Thread, a []decaf.Value) (decaf.Value, error) {
		return newString(t, countryCurrencies[t.VM().GoString(a[0].Ref())], true)
	})
	// symbol(code, language, country): the symbol of a currency in a
	// locale, or null to use the code.
	reg(currency, "symbol", "(Ljava/lang/String;Ljava/lang/String;Ljava/lang/String;)Ljava/lang/String;", func(t *decaf.Thread, a []decaf.Value) (decaf.Value, error) {
		vm := t.VM()
		key := vm.GoString(a[1].Ref()) + "_" + vm.GoString(a[2].Ref()) + "/" + vm.GoString(a[0].Ref())
		return newString(t, currencySymbols[key], true)
	})

	// weekData(language, country): the first day of the week << 8 | the
	// minimal days in the first week, for the locale's region: its
	// country, else its language's likely region, else the default.
	reg("java/util/Calendar", "weekData", "(Ljava/lang/String;Ljava/lang/String;)I", func(t *decaf.Thread, a []decaf.Value) (decaf.Value, error) {
		vm := t.VM()
		region := vm.GoString(a[1].Ref())
		if region == "" {
			region = likelyRegions[vm.GoString(a[0].Ref())]
		}
		w, ok := weekData[region]
		if !ok {
			w = weekData["001"]
		}
		return decaf.Int(int32(w[0])<<8 | int32(w[1])), nil
	})
}
