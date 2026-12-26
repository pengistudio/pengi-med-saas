import { hash, pbkdf2Sync } from "node:crypto";
import forge from "node-forge";

// Opening a P12 repeats a hash thousands of times to turn the password into a
// key. node-forge does it in JavaScript, which was most of a signature and
// blocked the only thread. Here only those hashes run in Node's crypto: forge
// still parses, checks the MAC, decrypts and reports the errors. Nothing is
// kept between signatures.

type Digest = Pick<
	forge.md.MessageDigest,
	"algorithm" | "digestLength" | "blockLength"
>;

// forge's names, equal to OpenSSL's. Any other digest stays in forge.
const NATIVE_DIGESTS = new Set(["sha1", "sha256", "sha384", "sha512"]);
const MAX_NATIVE_ITERATIONS = 2 ** 31 - 1;

type Pbkdf2 = (
	password: string,
	salt: string,
	iterations: number,
	keyLength: number,
	md?: Digest | string | null,
	callback?: unknown,
) => string;

type Pkcs12Kdf = (
	password: string | null | undefined,
	salt: forge.util.ByteBuffer,
	id: number,
	iterations: number,
	length: number,
	md?: Digest | null,
) => forge.util.ByteBuffer;

// @types/node-forge leaves out these internals or types them as read-only.
const internals = forge as unknown as {
	options: { usePureJavaScript: boolean };
	pkcs5: { pbkdf2: Pbkdf2 };
	pki: { pbe: { generatePkcs12Key: Pkcs12Kdf } };
	pkcs12: { generateKey: Pkcs12Kdf };
};

// usePureJavaScript is forge's own switch for its JavaScript implementations.
const isNative = (md: Digest): boolean =>
	!internals.options.usePureJavaScript && NATIVE_DIGESTS.has(md.algorithm);

// One byte per character, forge's representation of binary data. The rest
// (a password with "€") would lose bits on the way to a Buffer.
const isBinaryString = (value: unknown): value is string =>
	typeof value === "string" &&
	Buffer.from(value, "latin1").toString("latin1") === value;

/** A forge message digest whose hash is computed by Node. */
function nativeDigest({ algorithm, digestLength, blockLength }: Digest) {
	let input = "";
	return {
		algorithm,
		digestLength,
		blockLength,
		start() {
			input = "";
		},
		update(bytes: string) {
			input += bytes;
		},
		digest: () =>
			forge.util.createBuffer(
				hash(algorithm, Buffer.from(input, "latin1"), "binary"),
			),
	};
}

const forgePbkdf2 = internals.pkcs5.pbkdf2;
const forgePkcs12Kdf = internals.pki.pbe.generatePkcs12Key;

// PBES2 (AES files). forge has a native path, but its P12 reader passes the
// digest as an object and that path only takes a name.
internals.pkcs5.pbkdf2 = (
	password,
	salt,
	iterations,
	keyLength,
	md,
	callback,
) => {
	const native =
		md !== null &&
		typeof md === "object" &&
		isNative(md) &&
		!callback &&
		isBinaryString(password) &&
		isBinaryString(salt) &&
		iterations >= 1 &&
		iterations <= MAX_NATIVE_ITERATIONS;
	if (!native)
		return forgePbkdf2(password, salt, iterations, keyLength, md, callback);
	return pbkdf2Sync(
		Buffer.from(password, "latin1"),
		Buffer.from(salt, "latin1"),
		iterations,
		keyLength,
		md.algorithm,
	).toString("latin1");
};

// The PKCS#12 derivation (MAC of every file, 3DES and RC2 files) has no
// equivalent in Node: forge's runs as is, with a native hash.
const pkcs12Kdf: Pkcs12Kdf = (password, salt, id, iterations, length, md) => {
	const digest = md ?? forge.md.sha1.create();
	return forgePkcs12Kdf(
		password,
		salt,
		id,
		iterations,
		length,
		isNative(digest) ? nativeDigest(digest) : digest,
	);
};
internals.pki.pbe.generatePkcs12Key = pkcs12Kdf;
internals.pkcs12.generateKey = pkcs12Kdf;
