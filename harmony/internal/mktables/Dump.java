// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

import java.io.PrintStream;
import java.util.TreeMap;
import java.util.TreeSet;

import com.ibm.icu.impl.ICUResourceBundle;
import com.ibm.icu.impl.ZoneMeta;
import com.ibm.icu.lang.UCharacter;
import com.ibm.icu.lang.UCharacterDirection;
import com.ibm.icu.lang.UProperty;
import com.ibm.icu.text.TimeZoneNames;
import com.ibm.icu.util.Currency;
import com.ibm.icu.util.TimeZone;
import com.ibm.icu.util.ULocale;
import com.ibm.icu.util.UResourceBundle;

/**
 * Dumps the ICU4J data that the Go natives of java.lang and java.util use
 * in place of ICU4J: Unicode character properties and case mappings, and
 * English locale, currency, week and time zone data. Run on ICU4J 4.8.2;
 * mktables turns the output into Go tables. Each line is a record kind
 * followed by tab-separated fields.
 */
public class Dump {
    // Property bits, as the natives of java.lang.Character read them.
    static final int MIRRORED = 1 << 10, WHITESPACE = 1 << 11,
            IGNORABLE = 1 << 12, ID_START = 1 << 13, ID_PART = 1 << 14,
            CASED = 1 << 15, CASE_IGNORABLE = 1 << 16, SOFT_DOTTED = 1 << 17,
            CCC_0 = 1 << 18, CCC_230 = 1 << 19, LOWERCASE = 1 << 26,
            UPPERCASE = 1 << 27;

    // The date ICU's time zone names are looked up for.
    static final long NAME_DATE = 1325376000000L; // 2012-01-01T00:00Z

    static PrintStream out;

    public static void main(String[] args) throws Exception {
        out = new PrintStream(System.out, false, "UTF-8");
        chars();
        locales();
        currencies();
        weeks();
        zones();
        out.flush();
    }

    static String hex(int cp) {
        return Integer.toHexString(cp);
    }

    static String hexes(String s) {
        StringBuilder b = new StringBuilder();
        for (int i = 0; i < s.length(); i += Character.charCount(s.codePointAt(i))) {
            if (b.length() > 0) {
                b.append(' ');
            }
            b.append(hex(s.codePointAt(i)));
        }
        return b.toString();
    }

    // CHAR first last props numeric lower upper title: a run of code points
    // with the same properties; the mappings are deltas from the code point.
    // FULLUPPER/FULLLOWER cp mapping: the context-free full case mappings that
    // differ from the simple ones.
    static void chars() {
        String last = null;
        int first = 0;
        for (int cp = 0; cp <= 0x110000; cp++) {
            String rec = cp == 0x110000 ? "" : charRecord(cp);
            if (!rec.equals(last)) {
                if (last != null) {
                    out.println("CHAR\t" + hex(first) + "\t" + hex(cp - 1) + "\t" + last);
                }
                last = rec;
                first = cp;
            }
        }
        for (int cp = 0; cp < 0x110000; cp++) {
            String s = new String(Character.toChars(cp));
            String up = UCharacter.toUpperCase(ULocale.ROOT, s);
            if (!up.equals(new String(Character.toChars(UCharacter.toUpperCase(cp))))) {
                out.println("FULLUPPER\t" + hex(cp) + "\t" + hexes(up));
            }
            String low = UCharacter.toLowerCase(ULocale.ROOT, s);
            if (!low.equals(new String(Character.toChars(UCharacter.toLowerCase(cp))))) {
                out.println("FULLLOWER\t" + hex(cp) + "\t" + hexes(low));
            }
        }
    }

    static String charRecord(int cp) {
        int type = UCharacter.getType(cp);
        // Java's category values skip 17.
        if (type > Character.FORMAT) {
            type++;
        }
        int props = type;
        int dir = type == Character.UNASSIGNED ? -1 : direction(UCharacter.getDirectionality(cp));
        props |= (dir + 1) << 5;
        if (UCharacter.isMirrored(cp)) {
            props |= MIRRORED;
        }
        if (UCharacter.isWhitespace(cp)) {
            props |= WHITESPACE;
        }
        if (UCharacter.isIdentifierIgnorable(cp)) {
            props |= IGNORABLE;
        }
        if (UCharacter.isUnicodeIdentifierStart(cp)) {
            props |= ID_START;
        }
        if (UCharacter.isUnicodeIdentifierPart(cp)) {
            props |= ID_PART;
        }
        if (UCharacter.hasBinaryProperty(cp, UProperty.CASED)) {
            props |= CASED;
        }
        if (UCharacter.hasBinaryProperty(cp, UProperty.CASE_IGNORABLE)) {
            props |= CASE_IGNORABLE;
        }
        if (UCharacter.hasBinaryProperty(cp, UProperty.SOFT_DOTTED)) {
            props |= SOFT_DOTTED;
        }
        if (UCharacter.hasBinaryProperty(cp, UProperty.LOWERCASE)) {
            props |= LOWERCASE;
        }
        if (UCharacter.hasBinaryProperty(cp, UProperty.UPPERCASE)) {
            props |= UPPERCASE;
        }
        int ccc = UCharacter.getCombiningClass(cp);
        if (ccc == 0) {
            props |= CCC_0;
        } else if (ccc == 230) {
            props |= CCC_230;
        }
        props |= (UCharacter.digit(cp, 36) + 1) << 20;
        return hex(props) + "\t" + UCharacter.getNumericValue(cp) + "\t"
                + (UCharacter.toLowerCase(cp) - cp) + "\t"
                + (UCharacter.toUpperCase(cp) - cp) + "\t"
                + (UCharacter.toTitleCase(cp) - cp);
    }

    // direction maps ICU's bidi class to Java's.
    static int direction(int d) {
        switch (d) {
        case UCharacterDirection.LEFT_TO_RIGHT: return Character.DIRECTIONALITY_LEFT_TO_RIGHT;
        case UCharacterDirection.RIGHT_TO_LEFT: return Character.DIRECTIONALITY_RIGHT_TO_LEFT;
        case UCharacterDirection.EUROPEAN_NUMBER: return Character.DIRECTIONALITY_EUROPEAN_NUMBER;
        case UCharacterDirection.EUROPEAN_NUMBER_SEPARATOR: return Character.DIRECTIONALITY_EUROPEAN_NUMBER_SEPARATOR;
        case UCharacterDirection.EUROPEAN_NUMBER_TERMINATOR: return Character.DIRECTIONALITY_EUROPEAN_NUMBER_TERMINATOR;
        case UCharacterDirection.ARABIC_NUMBER: return Character.DIRECTIONALITY_ARABIC_NUMBER;
        case UCharacterDirection.COMMON_NUMBER_SEPARATOR: return Character.DIRECTIONALITY_COMMON_NUMBER_SEPARATOR;
        case UCharacterDirection.BLOCK_SEPARATOR: return Character.DIRECTIONALITY_PARAGRAPH_SEPARATOR;
        case UCharacterDirection.SEGMENT_SEPARATOR: return Character.DIRECTIONALITY_SEGMENT_SEPARATOR;
        case UCharacterDirection.WHITE_SPACE_NEUTRAL: return Character.DIRECTIONALITY_WHITESPACE;
        case UCharacterDirection.OTHER_NEUTRAL: return Character.DIRECTIONALITY_OTHER_NEUTRALS;
        case UCharacterDirection.LEFT_TO_RIGHT_EMBEDDING: return Character.DIRECTIONALITY_LEFT_TO_RIGHT_EMBEDDING;
        case UCharacterDirection.LEFT_TO_RIGHT_OVERRIDE: return Character.DIRECTIONALITY_LEFT_TO_RIGHT_OVERRIDE;
        case UCharacterDirection.RIGHT_TO_LEFT_ARABIC: return Character.DIRECTIONALITY_RIGHT_TO_LEFT_ARABIC;
        case UCharacterDirection.RIGHT_TO_LEFT_EMBEDDING: return Character.DIRECTIONALITY_RIGHT_TO_LEFT_EMBEDDING;
        case UCharacterDirection.RIGHT_TO_LEFT_OVERRIDE: return Character.DIRECTIONALITY_RIGHT_TO_LEFT_OVERRIDE;
        case UCharacterDirection.POP_DIRECTIONAL_FORMAT: return Character.DIRECTIONALITY_POP_DIRECTIONAL_FORMAT;
        case UCharacterDirection.DIR_NON_SPACING_MARK: return Character.DIRECTIONALITY_NONSPACING_MARK;
        case UCharacterDirection.BOUNDARY_NEUTRAL: return Character.DIRECTIONALITY_BOUNDARY_NEUTRAL;
        }
        throw new IllegalStateException("bidi class " + d);
    }

    // LANGUAGE/COUNTRY/VARIANT code name: English display names.
    // ISO3LANGUAGE/ISO3COUNTRY code code3: the ISO codes, in ICU's order.
    // AVAILABLE language country variant: the available locales.
    // LIKELY language region: the likely region of a language alone.
    static void locales() {
        UResourceBundle en = UResourceBundle.getBundleInstance(ICUResourceBundle.ICU_LANG_BASE_NAME, "en");
        table(en, "Languages", "LANGUAGE");
        table(UResourceBundle.getBundleInstance(ICUResourceBundle.ICU_REGION_BASE_NAME, "en"), "Countries", "COUNTRY");
        table(en, "Variants", "VARIANT");
        for (String l : ULocale.getISOLanguages()) {
            out.println("ISO3LANGUAGE\t" + l + "\t" + new ULocale(l).getISO3Language());
            String region = ULocale.addLikelySubtags(new ULocale(l)).getCountry();
            if (region.length() > 0) {
                out.println("LIKELY\t" + l + "\t" + region);
            }
        }
        for (String c : ULocale.getISOCountries()) {
            out.println("ISO3COUNTRY\t" + c + "\t" + new ULocale("_" + c).getISO3Country());
        }
        TreeSet<String> seen = new TreeSet<String>();
        for (ULocale l : ULocale.getAvailableLocales()) {
            String rec = l.getLanguage() + "\t" + l.getCountry() + "\t" + l.getVariant();
            if (seen.add(rec)) {
                out.println("AVAILABLE\t" + rec);
            }
        }
    }

    static void table(UResourceBundle b, String key, String kind) {
        UResourceBundle t = b.get(key);
        TreeMap<String, String> m = new TreeMap<String, String>();
        for (int i = 0; i < t.getSize(); i++) {
            UResourceBundle e = t.get(i);
            m.put(e.getKey(), e.getString());
        }
        for (String k : m.keySet()) {
            out.println(kind + "\t" + k + "\t" + m.get(k));
        }
    }

    // CURRENCY code digits: the currencies with English names, and their
    // fraction digits. COUNTRYCURRENCY country code: each country's
    // currency. SYMBOL language country code symbol: each available
    // locale's symbol for its country's currency.
    static void currencies() {
        UResourceBundle names = UResourceBundle.getBundleInstance(ICUResourceBundle.ICU_CURR_BASE_NAME, "en").get("Currencies");
        TreeSet<String> codes = new TreeSet<String>();
        for (int i = 0; i < names.getSize(); i++) {
            codes.add(names.get(i).getKey());
        }
        for (String c : ULocale.getISOCountries()) {
            Currency cur = Currency.getInstance(new ULocale("_" + c));
            if (cur != null) {
                codes.add(cur.getCurrencyCode());
                out.println("COUNTRYCURRENCY\t" + c + "\t" + cur.getCurrencyCode());
            }
        }
        for (String code : codes) {
            out.println("CURRENCY\t" + code + "\t" + Currency.getInstance(code).getDefaultFractionDigits());
        }
        TreeSet<String> seen = new TreeSet<String>();
        for (ULocale l : ULocale.getAvailableLocales()) {
            if (l.getCountry().length() == 0 || !seen.add(l.getLanguage() + "_" + l.getCountry())) {
                continue;
            }
            Currency cur = Currency.getInstance(new ULocale(l.getLanguage() + "_" + l.getCountry()));
            if (cur == null) {
                continue;
            }
            String sym = cur.getSymbol(new ULocale(l.getLanguage() + "_" + l.getCountry()));
            out.println("SYMBOL\t" + l.getLanguage() + "\t" + l.getCountry() + "\t" + cur.getCurrencyCode() + "\t" + sym);
        }
    }

    // WEEK region first minimal: each region's first day of the week and
    // minimal days in the first week; region 001 is the default.
    static void weeks() {
        UResourceBundle weekData = UResourceBundle.getBundleInstance(ICUResourceBundle.ICU_BASE_NAME,
                "supplementalData", ICUResourceBundle.ICU_DATA_CLASS_LOADER).get("weekData");
        TreeMap<String, int[]> m = new TreeMap<String, int[]>();
        for (int i = 0; i < weekData.getSize(); i++) {
            UResourceBundle e = weekData.get(i);
            m.put(e.getKey(), e.getIntVector());
        }
        for (String r : m.keySet()) {
            out.println("WEEK\t" + r + "\t" + m.get(r)[0] + "\t" + m.get(r)[1]);
        }
    }

    // ZONE id canonical shortStd longStd shortDst longDst: the available
    // zone IDs, the canonical ID each is an alias of, and its English
    // names ("" where ICU has none).
    static void zones() {
        TimeZoneNames names = TimeZoneNames.getInstance(ULocale.ENGLISH);
        TimeZoneNames.NameType[] types = {
            TimeZoneNames.NameType.SHORT_STANDARD, TimeZoneNames.NameType.LONG_STANDARD,
            TimeZoneNames.NameType.SHORT_DAYLIGHT, TimeZoneNames.NameType.LONG_DAYLIGHT,
        };
        for (String id : TimeZone.getAvailableIDs()) {
            String canon = ZoneMeta.getCanonicalCLDRID(id);
            StringBuilder b = new StringBuilder("ZONE\t" + id + "\t" + (canon == null ? id : canon));
            for (TimeZoneNames.NameType t : types) {
                String n = canon == null ? null : names.getDisplayName(canon, t, NAME_DATE);
                b.append('\t').append(n == null ? "" : n);
            }
            out.println(b);
        }
    }
}
