// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Media Authors

package lib;

import java.io.*;
import java.nio.*;
import java.nio.charset.*;
import java.util.*;
import java.util.zip.*;

// Streams exercises java.io, serialization, java.util.zip, buffers and
// charsets, all in memory.
public class Streams {
	static class Point implements Serializable {
		private static final long serialVersionUID = 1L;
		int x, y;
		transient int cache = 99;
		String label;
		List<Point> next = new ArrayList<Point>();

		Point(int x, int y, String label) {
			this.x = x;
			this.y = y;
			this.label = label;
		}

		public String toString() {
			return label + "(" + x + "," + y + ")" + cache + next;
		}
	}

	static class Custom implements Externalizable {
		int v;

		public Custom() {
		}

		Custom(int v) {
			this.v = v;
		}

		public void writeExternal(ObjectOutput out) throws IOException {
			out.writeInt(v * 2);
		}

		public void readExternal(ObjectInput in) throws IOException {
			v = in.readInt() + 1;
		}
	}

	static String hex(byte[] b, int n) {
		StringBuilder sb = new StringBuilder();
		for (int i = 0; i < n && i < b.length; i++) {
			sb.append(String.format("%02x", b[i] & 0xff));
		}
		return sb.toString();
	}

	public static void main(String[] args) throws Exception {
		ByteArrayOutputStream bos = new ByteArrayOutputStream();
		DataOutputStream dos = new DataOutputStream(bos);
		dos.writeInt(-2);
		dos.writeLong(1L << 40);
		dos.writeDouble(Math.PI);
		dos.writeFloat(1.5f);
		dos.writeShort(65535);
		dos.writeBoolean(true);
		dos.writeUTF("héllo\u0000😀");
		dos.writeChars("ab");
		dos.close();
		byte[] data = bos.toByteArray();
		System.out.println(data.length + " " + hex(data, data.length));
		DataInputStream dis = new DataInputStream(new ByteArrayInputStream(data));
		System.out.println(dis.readInt() + " " + dis.readLong() + " " + dis.readDouble() + " " + dis.readFloat() + " " + dis.readUnsignedShort() + " " + dis.readBoolean() + " " + dis.readUTF().length() + " " + dis.readChar() + dis.readChar() + " " + dis.read());

		ByteArrayOutputStream obytes = new ByteArrayOutputStream();
		ObjectOutputStream oos = new ObjectOutputStream(obytes);
		Point a = new Point(1, 2, "a");
		Point b = new Point(3, 4, "b");
		a.next.add(b);
		b.next.add(new Point(5, 6, "c"));
		Map<String, Object> map = new TreeMap<String, Object>();
		map.put("int", 5);
		map.put("arr", new int[] { 1, 2, 3 });
		map.put("date", new Date(0));
		map.put("big", new java.math.BigDecimal("1.25"));
		oos.writeObject(a);
		oos.writeObject(map);
		oos.writeObject(a);
		oos.writeObject(new Custom(20));
		oos.writeObject(Thread.State.BLOCKED);
		oos.writeObject(new String[] { "x", null });
		oos.close();
		ObjectInputStream ois = new ObjectInputStream(new ByteArrayInputStream(obytes.toByteArray()));
		Point ra = (Point) ois.readObject();
		@SuppressWarnings("unchecked")
		Map<String, Object> rm = (Map<String, Object>) ois.readObject();
		System.out.println(ra + " " + (ois.readObject() == ra) + " " + rm.keySet() + " " + Arrays.toString((int[]) rm.get("arr")) + " " + ((Date) rm.get("date")).getTime() + " " + rm.get("big") + " " + ((Custom) ois.readObject()).v
				+ " " + ois.readObject() + " " + Arrays.toString((String[]) ois.readObject()));
		System.out.println(ObjectStreamClass.lookup(Point.class).getSerialVersionUID() + " " + ObjectStreamClass.lookup(java.util.ArrayList.class).getSerialVersionUID());
		try {
			new ObjectOutputStream(new ByteArrayOutputStream()).writeObject(new Object());
		} catch (NotSerializableException e) {
			System.out.println("NotSerializableException " + e.getMessage());
		}

		BufferedReader br = new BufferedReader(new StringReader("line one\nline two\r\nline three"));
		String line;
		int n = 0;
		while ((line = br.readLine()) != null) {
			System.out.print(++n + ":" + line + "|");
		}
		System.out.println();
		StringWriter sw = new StringWriter();
		PrintWriter pw = new PrintWriter(sw);
		pw.printf("%s=%d%n", "x", 3);
		pw.println(2.5);
		pw.print(new char[] { 'o', 'k' });
		pw.flush();
		System.out.println(sw.toString().replace("\n", "\\n"));
		PushbackReader pr = new PushbackReader(new CharArrayReader("xyz".toCharArray()), 2);
		int ch = pr.read();
		pr.unread(ch);
		System.out.println((char) pr.read() + "" + (char) pr.read());
		StreamTokenizer st = new StreamTokenizer(new StringReader("word 12.5 'quoted' x=y"));
		StringBuilder toks = new StringBuilder();
		while (st.nextToken() != StreamTokenizer.TT_EOF) {
			toks.append(st.ttype).append(':').append(st.ttype == StreamTokenizer.TT_NUMBER ? String.valueOf(st.nval) : st.sval).append(' ');
		}
		System.out.println(toks);
		Reader isr = new InputStreamReader(new ByteArrayInputStream("añ€😀".getBytes("UTF-8")), "UTF-8");
		char[] cbuf = new char[10];
		System.out.println(isr.read(cbuf) + " " + new String(cbuf, 0, 5));
		ByteArrayOutputStream wb = new ByteArrayOutputStream();
		Writer osw = new OutputStreamWriter(wb, "UTF-16LE");
		osw.write("hi€");
		osw.close();
		System.out.println(hex(wb.toByteArray(), 100));
		SequenceInputStream seq = new SequenceInputStream(new ByteArrayInputStream(new byte[] { 1, 2 }), new ByteArrayInputStream(new byte[] { 3 }));
		System.out.println(seq.read() + seq.read() + seq.read() + " " + seq.read());
		PipedInputStream pin = new PipedInputStream();
		final PipedOutputStream pout = new PipedOutputStream(pin);
		Thread writer = new Thread() {
			public void run() {
				try {
					pout.write("piped".getBytes());
					pout.close();
				} catch (IOException e) {
					throw new RuntimeException(e);
				}
			}
		};
		writer.start();
		ByteArrayOutputStream got = new ByteArrayOutputStream();
		int c;
		while ((c = pin.read()) != -1) {
			got.write(c);
		}
		writer.join();
		System.out.println(got);

		byte[] text = new byte[5000];
		for (int i = 0; i < text.length; i++) {
			text[i] = (byte) ("the quick brown fox ".charAt(i % 20) + (i / 1000));
		}
		CRC32 crc = new CRC32();
		crc.update(text);
		Adler32 adler = new Adler32();
		adler.update(text, 10, 100);
		System.out.println(Long.toHexString(crc.getValue()) + " " + Long.toHexString(adler.getValue()));
		for (int level : new int[] { Deflater.NO_COMPRESSION, Deflater.BEST_SPEED, Deflater.DEFAULT_COMPRESSION, Deflater.BEST_COMPRESSION }) {
			Deflater def = new Deflater(level);
			def.setInput(text);
			def.finish();
			byte[] comp = new byte[8000];
			int clen = def.deflate(comp);
			Inflater inf = new Inflater();
			inf.setInput(comp, 0, clen);
			byte[] back = new byte[6000];
			int blen = inf.inflate(back);
			System.out.println(level + " " + def.finished() + " " + (clen < text.length || level == 0) + " " + def.getTotalIn() + " " + blen + " " + inf.finished() + " " + inf.getRemaining() + " " + Arrays.equals(Arrays.copyOf(back, blen), text) + " " + inf.getTotalOut());
			def.end();
			inf.end();
		}
		Deflater raw = new Deflater(9, true);
		raw.setInput("aaaaaaaaaaaaaaaaaaaaaaaaaaaaaabbbbb".getBytes());
		raw.finish();
		byte[] rbuf = new byte[100];
		int rlen = raw.deflate(rbuf);
		Inflater rinf = new Inflater(true);
		rinf.setInput(Arrays.copyOf(rbuf, rlen + 1));
		byte[] rout = new byte[100];
		int rl = rinf.inflate(rout);
		System.out.println(rl + " " + new String(rout, 0, rl) + " " + rinf.finished());
		Inflater bad = new Inflater();
		bad.setInput(new byte[] { 1, 2, 3, 4, 5 });
		try {
			bad.inflate(new byte[10]);
		} catch (DataFormatException e) {
			System.out.println("DataFormatException");
		}

		ByteArrayOutputStream gz = new ByteArrayOutputStream();
		GZIPOutputStream gout = new GZIPOutputStream(gz);
		gout.write(text);
		gout.close();
		GZIPInputStream gin = new GZIPInputStream(new ByteArrayInputStream(gz.toByteArray()));
		ByteArrayOutputStream gback = new ByteArrayOutputStream();
		byte[] tmp = new byte[333];
		int k;
		while ((k = gin.read(tmp)) > 0) {
			gback.write(tmp, 0, k);
		}
		System.out.println(Arrays.equals(gback.toByteArray(), text) + " " + hex(gz.toByteArray(), 4));

		ByteArrayOutputStream zbytes = new ByteArrayOutputStream();
		ZipOutputStream zout = new ZipOutputStream(zbytes);
		zout.setComment("archive");
		ZipEntry e1 = new ZipEntry("dir/a.txt");
		e1.setTime(1000000000000L);
		zout.putNextEntry(e1);
		zout.write("first entry".getBytes());
		zout.closeEntry();
		ZipEntry e2 = new ZipEntry("b.bin");
		e2.setMethod(ZipEntry.STORED);
		e2.setSize(3);
		e2.setCompressedSize(3);
		CRC32 c2 = new CRC32();
		c2.update(new byte[] { 7, 8, 9 });
		e2.setCrc(c2.getValue());
		zout.putNextEntry(e2);
		zout.write(new byte[] { 7, 8, 9 });
		zout.closeEntry();
		zout.close();
		ZipInputStream zin = new ZipInputStream(new ByteArrayInputStream(zbytes.toByteArray()));
		ZipEntry ze;
		while ((ze = zin.getNextEntry()) != null) {
			ByteArrayOutputStream eb = new ByteArrayOutputStream();
			while ((k = zin.read(tmp)) > 0) {
				eb.write(tmp, 0, k);
			}
			System.out.println(ze.getName() + " " + ze.getMethod() + " " + ze.isDirectory() + " " + eb.size() + " " + (ze.getMethod() == ZipEntry.STORED ? Long.toHexString(ze.getCrc()) : "-") + " " + (ze.getName().startsWith("dir") ? new String(eb.toByteArray()) : Arrays.toString(eb.toByteArray())));
		}
		zin.close();

		ByteBuffer bb = ByteBuffer.allocate(16);
		bb.putInt(0x01020304).putShort((short) -1).put((byte) 9).putDouble(1.0);
		bb.flip();
		System.out.println(bb.remaining() + " " + bb.getInt() + " " + bb.order() + " " + bb.getShort() + " " + bb.get() + " " + bb.getDouble() + " " + bb.hasRemaining());
		ByteBuffer le = ByteBuffer.wrap(new byte[] { 1, 0, 0, 0, 2, 0 }).order(ByteOrder.LITTLE_ENDIAN);
		System.out.println(le.getInt() + " " + le.getShort() + " " + le.position() + " " + ByteBuffer.allocateDirect(8).putLong(0, -1L).getInt(4) + " " + le.asReadOnlyBuffer().isReadOnly());
		CharBuffer cb = CharBuffer.wrap("charbuffer");
		cb.position(4);
		System.out.println(cb.slice() + " " + cb.subSequence(0, 2) + " " + IntBuffer.wrap(new int[] { 3, 4 }).get(1) + " " + LongBuffer.allocate(2).capacity());
		Charset utf8 = Charset.forName("UTF-8");
		ByteBuffer enc = utf8.encode("€uro");
		System.out.println(enc.remaining() + " " + utf8.decode(enc) + " " + utf8.name() + " " + Charset.forName("latin1").name() + " " + Charset.isSupported("US-ASCII") + " " + utf8.aliases().contains("UTF8"));
		CharsetDecoder strict = Charset.forName("US-ASCII").newDecoder().onMalformedInput(CodingErrorAction.REPORT);
		try {
			strict.decode(ByteBuffer.wrap(new byte[] { 'a', (byte) 0xff }));
		} catch (CharacterCodingException e) {
			System.out.println("MalformedInput " + e.getClass().getSimpleName());
		}
		System.out.println(new String(new byte[] { 'a', (byte) 0xff, 'b' }, "US-ASCII") + " " + new String(new byte[] { (byte) 0xc3 }, "UTF-8").length() + " " + Arrays.toString("ab".getBytes("UTF-16")));
		try {
			"x".getBytes("NO-SUCH-CHARSET");
		} catch (UnsupportedEncodingException e) {
			System.out.println("UnsupportedEncodingException " + e.getMessage());
		}
	}
}
