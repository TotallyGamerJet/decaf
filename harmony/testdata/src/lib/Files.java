// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Media Authors

package lib;

import java.io.*;
import java.nio.*;
import java.nio.channels.*;
import java.util.*;

// Files exercises java.io.File, file streams, RandomAccessFile and file
// channels, with relative paths in an empty working directory.
public class Files {
	static String read(File f) throws IOException {
		FileInputStream in = new FileInputStream(f);
		ByteArrayOutputStream out = new ByteArrayOutputStream();
		byte[] buf = new byte[7];
		int n;
		while ((n = in.read(buf)) != -1) {
			out.write(buf, 0, n);
		}
		in.close();
		return out.toString("UTF-8");
	}

	static List<String> list(File dir) {
		String[] names = dir.list();
		if (names == null) {
			return null;
		}
		List<String> l = new ArrayList<String>(Arrays.asList(names));
		Collections.sort(l);
		return l;
	}

	public static void main(String[] args) throws Exception {
		File dir = new File("work");
		System.out.println(dir.exists() + " " + dir.mkdir() + " " + dir.exists() + " " + dir.isDirectory() + " " + dir.isFile() + " " + dir.mkdir() + " " + new File("work/a/b/c").mkdirs() + " " + list(dir));
		File f = new File(dir, "hello.txt");
		System.out.println(f.getPath() + " " + f.getName() + " " + f.getParent() + " " + f.isAbsolute() + " " + f.exists() + " " + f.length() + " " + new File("work/./a/../hello.txt").getCanonicalFile().getName());
		FileOutputStream out = new FileOutputStream(f);
		out.write("héllo, file\n".getBytes("UTF-8"));
		out.close();
		System.out.println(f.exists() + " " + f.isFile() + " " + f.length() + " " + f.canRead() + " [" + read(f) + "]");
		Writer w = new OutputStreamWriter(new FileOutputStream(f, true), "UTF-8");
		w.write("appended line\n");
		w.close();
		BufferedReader br = new BufferedReader(new FileReader(f));
		System.out.println(br.readLine().length() + " " + br.readLine() + " " + br.readLine());
		br.close();
		PrintWriter pw = new PrintWriter(new File(dir, "nums.txt"));
		for (int i = 0; i < 5; i++) {
			pw.println(i * i);
		}
		pw.close();
		Scanner sc = new Scanner(new File(dir, "nums.txt"));
		int sum = 0;
		while (sc.hasNextInt()) {
			sum += sc.nextInt();
		}
		sc.close();
		System.out.println("sum " + sum + " " + list(dir));

		RandomAccessFile raf = new RandomAccessFile(new File(dir, "data.bin"), "rw");
		raf.writeInt(0x11223344);
		raf.writeLong(-2);
		raf.writeUTF("raf");
		System.out.println(raf.length() + " " + raf.getFilePointer());
		raf.seek(4);
		System.out.println(raf.readLong() + " " + raf.readUTF() + " " + raf.read());
		raf.seek(1);
		raf.write(0x7f);
		raf.setLength(6);
		raf.seek(0);
		byte[] six = new byte[6];
		raf.readFully(six);
		System.out.println(Arrays.toString(six) + " " + raf.length());
		raf.setLength(10);
		System.out.println(raf.length());
		raf.close();

		FileChannel ch = new RandomAccessFile(new File(dir, "chan.bin"), "rw").getChannel();
		ByteBuffer bb = ByteBuffer.allocate(12);
		bb.putInt(1).putInt(2).putInt(3).flip();
		System.out.println(ch.write(bb) + " " + ch.position() + " " + ch.size());
		ByteBuffer direct = ByteBuffer.allocateDirect(8);
		System.out.println(ch.read(direct, 4) + " " + direct.getInt(0) + " " + direct.getInt(4));
		ch.truncate(8);
		ch.position(0);
		ByteBuffer back = ByteBuffer.allocate(16);
		System.out.println(ch.read(back) + " " + back.getInt(0) + " " + ch.read(back) + " " + ch.size());
		MappedByteBuffer mb = ch.map(FileChannel.MapMode.READ_WRITE, 0, 8);
		mb.putInt(4, 99);
		mb.force();
		ch.close();
		DataInputStream din = new DataInputStream(new FileInputStream(new File(dir, "chan.bin")));
		System.out.println(din.readInt() + " " + din.readInt());
		din.close();
		FileChannel src = new FileInputStream(f).getChannel();
		FileChannel dst = new FileOutputStream(new File(dir, "copy.txt")).getChannel();
		System.out.println(src.transferTo(0, src.size(), dst) + " " + dst.size());
		src.close();
		dst.close();

		File renamed = new File(dir, "renamed.txt");
		System.out.println(f.renameTo(renamed) + " " + f.exists() + " " + renamed.exists() + " " + read(new File(dir, "copy.txt")).equals(read(renamed)));
		System.out.println(new File(dir, "nope.txt").delete() + " " + renamed.delete() + " " + renamed.exists() + " " + dir.delete() + " " + list(dir));
		File[] filtered = dir.listFiles(new FilenameFilter() {
			public boolean accept(File d, String name) {
				return name.endsWith(".bin");
			}
		});
		List<String> fn = new ArrayList<String>();
		for (File x : filtered) {
			fn.add(x.getName());
		}
		Collections.sort(fn);
		System.out.println(fn + " " + new File("work/a").listFiles().length + " " + list(new File("missing")));
		try {
			new FileInputStream("missing/file.txt");
		} catch (FileNotFoundException e) {
			System.out.println("FileNotFoundException");
		}
		try {
			new FileOutputStream("work/a/b/c/../../nope/x.txt");
		} catch (FileNotFoundException e) {
			System.out.println("FileNotFoundException on write");
		}
		File tmp = File.createTempFile("pre", ".suf", dir);
		System.out.println(tmp.getName().startsWith("pre") + " " + tmp.getName().endsWith(".suf") + " " + tmp.length() + " " + tmp.delete());
		System.out.println(new File("work/a/b/c").delete() + " " + new File("work/a/b").delete() + " " + new File("work/a").delete() + " " + list(dir));
	}
}
