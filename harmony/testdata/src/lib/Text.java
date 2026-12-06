// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Media Authors

package lib;

import java.util.*;
import java.util.regex.*;

// Text exercises strings, formatting, number conversions and regular
// expressions.
public class Text {
	public static void main(String[] args) throws Exception {
		String s = "  Hello, Wörld! 123  ";
		System.out.println("[" + s.trim() + "] " + s.length() + " " + s.indexOf('o') + " " + s.lastIndexOf("l") + " " + s.toUpperCase() + s.toLowerCase());
		System.out.println(s.replace('l', 'L') + "|" + s.replaceAll("\\d+", "#") + "|" + s.replaceFirst("[A-Z]", "_") + "|" + s.contains("Wö"));
		System.out.println(Arrays.toString("a1b22c333d".split("\\d+")) + Arrays.toString("a,b,,c,,".split(",")) + Arrays.toString("a,b,,c,,".split(",", -1)));
		System.out.println("abc".compareTo("abd") + " " + "b".compareToIgnoreCase("A") + " " + "Hello".equalsIgnoreCase("hELLO") + " " + "hello".hashCode() + " " + "".isEmpty());
		System.out.println(String.valueOf(new char[] { 'x', 'y' }) + " " + "abcdef".substring(2, 4) + " " + "a-b-c".lastIndexOf('-', 2) + " " + "Mississippi".indexOf("ss", 3) + " " + "x".concat("y") + " " + "tESt".startsWith("ES", 1) + "abc".endsWith("bc"));
		String emoji = "a😀b";
		System.out.println(emoji.length() + " " + emoji.codePointCount(0, emoji.length()) + " " + Integer.toHexString(emoji.codePointAt(1)) + " " + new StringBuilder(emoji).reverse() + " " + emoji.getBytes("UTF-8").length + " " + emoji.getBytes("UTF-16BE").length);
		System.out.println(new String("héllo".getBytes("ISO-8859-1"), "ISO-8859-1") + " " + Arrays.toString("é€".getBytes("UTF-8")) + " " + new String(new byte[] { (byte) 0xe2, (byte) 0x82, (byte) 0xac }, "UTF-8"));

		StringBuilder sb = new StringBuilder("0123456789");
		sb.insert(3, "abc").delete(0, 2).deleteCharAt(0).replace(0, 3, "XY").setCharAt(1, 'z');
		sb.append(1.5f).append(true).append('c').append(42L).append((Object) null);
		System.out.println(sb + " " + sb.length() + " " + sb.indexOf("5") + " " + sb.charAt(3));

		System.out.println(String.format("%d|%5d|%-5d|%05d|%,d|%x|%X|%o|%+d|%(d", 42, 42, 42, 42, 1234567, 255, 255, 8, 5, -5));
		System.out.println(String.format("%f|%.2f|%10.3f|%-10.1f|%e|%.3E|%g|%a", Math.PI, Math.E, -1.5, 2.25, 12345.678, 0.000123, 0.0001, 1.0));
		System.out.println(String.format("%s|%10s|%-10s|%S|%c|%b|%n%%|%h|%2$s %1$s", "str", "right", "left", "up", 'c', null, "hi"));
		System.out.println(String.format("%08.3f|%,.2f|%.0f|%.0f|%.0f|%s|%s", 3.14159, 1234567.891, 0.5, 1.5, 2.5, 1e21, 100.0));

		System.out.println(String.format("%.2f|%.20f|%.1e|%.0e|%.3g|%g|%.1f|%.2f|%e|%.1f|%,.3f", -0.0001, 0.1, 9.95, 15.0, 1234.5, 1e-5, 0.05, 1.005, -0.0, 1e300, 1234.5678f));
		double[] ds = { 0.0, -0.0, 1.0, 0.1, 1.0 / 3, 100.0, 1e7, 1.0e-3, 9.999999e-4, 123456789.0, 1e21, 1e-5, Double.MAX_VALUE, Double.MIN_VALUE,
				Double.MIN_NORMAL, 4.35, 2.0 / 3, 1e23, 5e-324, 1.7976931348623157e308, 0.30000000000000004, Double.NaN, Double.POSITIVE_INFINITY, -1.25e-10 };
		StringBuilder out = new StringBuilder();
		for (double d : ds) {
			out.append(d).append(' ');
		}
		System.out.println(out);
		float[] fs = { 0.1f, 1.0f / 3, 1e10f, 3.4028235e38f, 1.4e-45f, 100f, 1e-3f, 16777216f, 0.3f };
		out.setLength(0);
		for (float f : fs) {
			out.append(f).append(' ');
		}
		System.out.println(out);
		System.out.println(Double.parseDouble("1e-310") + " " + Double.parseDouble("  -12.5e2 ") + " " + Double.valueOf("0x1.8p1") + " " + Float.parseFloat("3.4028236e38") + " " + Double.parseDouble("Infinity")
				+ " " + Double.parseDouble("2.2250738585072012e-308") + " " + Double.parseDouble(".5") + " " + Double.parseDouble("1.") + " " + Float.parseFloat("1.17549435E-38f"));
		try {
			Double.parseDouble("1.2.3");
		} catch (NumberFormatException e) {
			System.out.println("NFE");
		}
		System.out.println(Integer.MAX_VALUE + 1 + " " + Long.MIN_VALUE + " " + Integer.toString(-255, 16) + " " + Integer.toOctalString(-1) + " " + Long.toBinaryString(5) + " " + Integer.parseInt("-42") + " " + Integer.valueOf(127) .equals(127)
				+ " " + Integer.reverse(1) + " " + Integer.bitCount(255) + " " + Long.numberOfTrailingZeros(64) + " " + Integer.highestOneBit(100) + " " + Integer.rotateLeft(1, 33) + " " + Short.parseShort("-7") + " " + Byte.decode("0x10")
				+ " " + Character.getNumericValue('Z') + " " + Long.decode("#ff") + " " + Integer.signum(-9) + " " + Double.compare(0.0, -0.0) + " " + Float.floatToIntBits(-0f) + " " + Double.toHexString(-0.1) + " " + Long.parseLong("-9223372036854775808"));
		System.out.println(Character.isLetter('é') + " " + Character.isDigit('٣') + " " + Character.isWhitespace('\t') + " " + Character.toUpperCase('ß') + " " + Character.isUpperCase('A') + " " + Character.toChars(0x1F600).length
				+ " " + Character.isJavaIdentifierStart('$') + " " + Character.getType('a') + " " + Character.digit('f', 16) + " " + Character.forDigit(11, 16) + " " + (int) Character.toLowerCase('İ') + " " + Character.isSurrogatePair('\ud83d', '\ude00'));
		System.out.println("ǅungla".toUpperCase() + " " + "ΣΑΣ".toLowerCase() + " " + "straße".toUpperCase() + " " + "İ".toLowerCase().length() + " " + "TITLE".toLowerCase(Locale.ENGLISH));

		Pattern p = Pattern.compile("(\\w+)@(\\w+)\\.(com|org)");
		Matcher m = p.matcher("mail bob@example.com and amy@site.org now");
		while (m.find()) {
			System.out.println(m.group() + " " + m.group(1) + " " + m.group(3) + " " + m.start() + "-" + m.end());
		}
		System.out.println(m.replaceAll("<$2:$1>") + " " + "aaa".matches("a{2,3}") + " " + Pattern.matches("(?i)HELLO", "hello") + " " + Pattern.quote("a.b"));
		Matcher dm = Pattern.compile("(\\d{4})-(\\d{2})").matcher("on 2026-12 and 1999-01");
		StringBuffer buf = new StringBuffer();
		while (dm.find()) {
			dm.appendReplacement(buf, dm.group(2) + "/" + dm.group(1));
		}
		dm.appendTail(buf);
		System.out.println(buf + " " + Arrays.toString(Pattern.compile("\\s*;\\s*").split("a ; b;c ;d")) + " " + "x1y2z3".replaceAll("([a-z])(\\d)", "$2$1"));
		System.out.println("a\tb\nc".replaceAll("\\s", "_") + " " + "AbCd".replaceAll("(?<=[a-z])(?=[A-Z])", "-") + " " + "aaa".replaceAll("a*", "X") + " " + "été".matches("\\p{L}+") + " " + "x".matches("[^abc]"));
		try {
			Pattern.compile("(unclosed");
		} catch (PatternSyntaxException e) {
			System.out.println("bad pattern: " + e.getIndex());
		}
		Scanner sc = new Scanner("12 apples and 3.5 pears\nnext line");
		System.out.println(sc.nextInt() + " " + sc.next() + " " + sc.next() + " " + sc.nextDouble() + " " + sc.nextLine() + "|" + sc.nextLine() + "|" + sc.hasNext());
		Formatter f = new Formatter();
		f.format("%3$s %1$s %2$s", "a", "b", "c");
		System.out.println(f + " " + String.format("%-6b|%6.2s|", true, "xyz") + String.format("%tY-%<tm-%<td %<tH:%<tM:%<tS", new GregorianCalendar(2026, 11, 4, 13, 5, 9)));
	}
}
