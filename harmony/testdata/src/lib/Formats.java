// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package lib;

import java.text.*;
import java.util.*;

// Formats exercises java.text and the calendar classes in the en_US
// locale and the GMT time zone.
public class Formats {
	public static void main(String[] args) throws Exception {
		TimeZone gmt = TimeZone.getTimeZone("GMT");
		Date d = new Date(1764853509123L);
		SimpleDateFormat sdf = new SimpleDateFormat("yyyy-MM-dd'T'HH:mm:ss.SSSZ EEE EEEE MMM MMMM a h k D w", Locale.US);
		sdf.setTimeZone(gmt);
		System.out.println(sdf.format(d));
		SimpleDateFormat parse = new SimpleDateFormat("dd/MM/yyyy HH:mm", Locale.US);
		parse.setTimeZone(gmt);
		System.out.println(parse.parse("25/12/2020 18:30").getTime() + " " + parse.format(new Date(0)));
		try {
			parse.parse("not a date");
		} catch (ParseException e) {
			System.out.println("ParseException " + e.getErrorOffset());
		}
		DateFormat full = DateFormat.getDateTimeInstance(DateFormat.LONG, DateFormat.SHORT, Locale.US);
		full.setTimeZone(gmt);
		DateFormat medium = DateFormat.getDateInstance(DateFormat.MEDIUM, Locale.US);
		medium.setTimeZone(gmt);
		System.out.println(full.format(d) + " | " + medium.format(d));

		Calendar cal = new GregorianCalendar(gmt, Locale.US);
		cal.setTimeInMillis(0);
		cal.set(2024, Calendar.FEBRUARY, 28, 23, 59, 59);
		cal.add(Calendar.DAY_OF_MONTH, 1);
		System.out.println(cal.get(Calendar.YEAR) + "-" + (cal.get(Calendar.MONTH) + 1) + "-" + cal.get(Calendar.DAY_OF_MONTH) + " " + cal.get(Calendar.DAY_OF_WEEK) + " " + cal.getActualMaximum(Calendar.DAY_OF_MONTH) + " " + cal.get(Calendar.DAY_OF_YEAR)
				+ " " + ((GregorianCalendar) cal).isLeapYear(2100) + " " + cal.getTimeInMillis());
		cal.add(Calendar.MONTH, 12);
		cal.roll(Calendar.HOUR_OF_DAY, 2);
		System.out.println(cal.get(Calendar.YEAR) + " " + cal.get(Calendar.MONTH) + " " + cal.get(Calendar.DAY_OF_MONTH) + " " + cal.get(Calendar.HOUR_OF_DAY) + " " + cal.getFirstDayOfWeek() + " " + cal.getTimeZone().getID());
		System.out.println(gmt.getRawOffset() + " " + TimeZone.getTimeZone("GMT+05:30").getRawOffset() + " " + TimeZone.getTimeZone("GMT-8").getID() + " " + TimeZone.getDefault().getID());

		NumberFormat nf = NumberFormat.getInstance(Locale.US);
		System.out.println(nf.format(1234567.891) + " " + nf.format(-0.5) + " " + nf.parse("1,234.5") + " " + NumberFormat.getIntegerInstance(Locale.US).format(2.5) + " " + NumberFormat.getIntegerInstance(Locale.US).format(3.5));
		System.out.println(NumberFormat.getCurrencyInstance(Locale.US).format(-1234.5) + " " + NumberFormat.getPercentInstance(Locale.US).format(0.256) + " " + Currency.getInstance(Locale.US).getCurrencyCode() + " " + Currency.getInstance("EUR").getDefaultFractionDigits());
		DecimalFormat df = new DecimalFormat("#,##0.00;(#,##0.00)", DecimalFormatSymbols.getInstance(Locale.US));
		System.out.println(df.format(-1234.5) + " " + df.format(0.125) + " " + df.format(0.375) + " " + new DecimalFormat("0.###E0", new DecimalFormatSymbols(Locale.US)).format(123456) + " " + new DecimalFormat("000.0#", new DecimalFormatSymbols(Locale.US)).format(3.14159)
				+ " " + new DecimalFormat("#%", new DecimalFormatSymbols(Locale.US)).format(0.5) + " " + df.parse("(12.50)"));
		DecimalFormat big = new DecimalFormat("#,##0.###", new DecimalFormatSymbols(Locale.US));
		big.setRoundingMode(java.math.RoundingMode.DOWN);
		System.out.println(big.format(new java.math.BigDecimal("12345678901234567890.98765")) + " " + big.format(1e19) + " " + Double.isNaN(df.parse(df.getDecimalFormatSymbols().getNaN()).doubleValue()) + " " + big.format(Double.NEGATIVE_INFINITY));
		DecimalFormatSymbols de = new DecimalFormatSymbols(Locale.GERMANY);
		System.out.println(new DecimalFormat("#,##0.00", de).format(1234.5) + " " + de.getDecimalSeparator() + de.getGroupingSeparator());

		System.out.println(MessageFormat.format("{0} has {1,number,integer} items costing {2,number,#.00} on {3,date,yyyy}", "cart", 3, 9.5, d) + " | " + MessageFormat.format("'{'quoted'}' {0}", "x"));
		MessageFormat mf = new MessageFormat("There {0,choice,0#are no files|1#is one file|1<are {0,number,integer} files}.", Locale.US);
		for (int n : new int[] { 0, 1, 42 }) {
			System.out.print(mf.format(new Object[] { n }) + " ");
		}
		System.out.println();
		Object[] parsed = new MessageFormat("{0} and {1}").parse("left and right");
		System.out.println(Arrays.toString(parsed) + " " + new ChoiceFormat("0#none|1#one|2#many").format(5));

		Collator col = Collator.getInstance(Locale.US);
		String[] words = { "peach", "Péché", "péché", "pêche", "Peach", "apple", "Zebra", "zebra" };
		Arrays.sort(words, col);
		System.out.println(Arrays.toString(words) + " " + col.compare("a", "B") + " " + col.equals("a", "a"));
		col.setStrength(Collator.PRIMARY);
		System.out.println(col.compare("abc", "ABC") + " " + col.compare("é", "e"));

		BreakIterator wi = BreakIterator.getWordInstance(Locale.US);
		String sentence = "Hello, world! It's 3.5 o'clock.";
		wi.setText(sentence);
		StringBuilder ws = new StringBuilder();
		for (int s = wi.first(), e = wi.next(); e != BreakIterator.DONE; s = e, e = wi.next()) {
			ws.append('[').append(sentence, s, e).append(']');
		}
		System.out.println(ws);
		BreakIterator si = BreakIterator.getSentenceInstance(Locale.US);
		String para = "First one. Second one? Third!";
		si.setText(para);
		int count = 0;
		while (si.next() != BreakIterator.DONE) {
			count++;
		}
		System.out.println(count + " sentences");
		System.out.println(Normalizer.normalize("é", Normalizer.Form.NFD).length() + " " + Normalizer.normalize("e\u0301", Normalizer.Form.NFC).length() + " " + Normalizer.isNormalized("Å", Normalizer.Form.NFKC));
		StringCharacterIterator it = new StringCharacterIterator("abc");
		StringBuilder rev = new StringBuilder();
		for (char c = it.last(); c != CharacterIterator.DONE; c = it.previous()) {
			rev.append(c);
		}
		System.out.println(rev + " " + Locale.US + " " + Locale.FRANCE.getDisplayCountry(Locale.US) + " " + Locale.GERMAN.getDisplayLanguage(Locale.US) + " " + new Locale("es", "MX").getDisplayName(Locale.US) + " " + Locale.getDefault()
				+ " " + Locale.JAPAN.getISO3Country() + " " + Locale.CHINESE.getLanguage());
		System.out.println(String.format(Locale.FRANCE, "%,.2f", 1234567.891) + " " + String.format(Locale.GERMANY, "%,d", 1234567) + " " + "TITLE".toLowerCase(new Locale("tr")) + " " + "title".toUpperCase(new Locale("tr")));
	}
}
