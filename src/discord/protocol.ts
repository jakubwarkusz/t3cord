import {
	DISCORD_IPC_OPCODE,
	type DiscordIpcFrame,
	type DiscordIpcOpcode,
} from "../types/discord.ts";

const HEADER_BYTES = 8;
const MAX_FRAME_BYTES = 10 * 1024 * 1024;
const VALID_OPCODES = new Set<number>(Object.values(DISCORD_IPC_OPCODE));

/** Result of decoding a stream chunk into zero or more IPC frames. */
export type DecodeFramesResult = {
	/** Complete frames parsed from the input buffer. */
	readonly frames: readonly DiscordIpcFrame[];
	/** Trailing incomplete bytes to prepend to the next incoming chunk. */
	readonly remainder: Buffer;
};

/** Encodes a Discord IPC opcode and JSON object payload into a binary frame. */
export function encodeIpcFrame(opcode: DiscordIpcOpcode, payload: Record<string, unknown>): Buffer {
	const json = JSON.stringify(payload);
	const bodyLength = Buffer.byteLength(json, "utf8");
	const buffer = Buffer.allocUnsafe(HEADER_BYTES + bodyLength);

	buffer.writeInt32LE(opcode, 0);
	buffer.writeInt32LE(bodyLength, 4);
	buffer.write(json, HEADER_BYTES, "utf8");

	return buffer;
}

/** Decodes all complete Discord IPC frames from a buffer and returns any trailing bytes. */
export function decodeIpcFrames(chunk: Buffer): DecodeFramesResult {
	const frames: DiscordIpcFrame[] = [];
	let offset = 0;

	while (offset + HEADER_BYTES <= chunk.length) {
		const rawOpcode = chunk.readInt32LE(offset);
		const bodyLength = chunk.readInt32LE(offset + 4);

		if (bodyLength < 0 || bodyLength > MAX_FRAME_BYTES) {
			throw new Error(`Invalid Discord IPC frame length: ${bodyLength}`);
		}

		if (offset + HEADER_BYTES + bodyLength > chunk.length) {
			break;
		}

		const rawBody = chunk.subarray(offset + HEADER_BYTES, offset + HEADER_BYTES + bodyLength);
		const parsed: unknown = JSON.parse(rawBody.toString("utf8"));
		if (parsed === null || typeof parsed !== "object" || Array.isArray(parsed)) {
			throw new Error("Discord IPC payload must be a JSON object");
		}

		if (!VALID_OPCODES.has(rawOpcode)) {
			throw new Error(`Unknown Discord IPC opcode: ${rawOpcode}`);
		}

		frames.push({
			opcode: rawOpcode as DiscordIpcOpcode,
			payload: parsed as Record<string, unknown>,
		});

		offset += HEADER_BYTES + bodyLength;
	}

	return {
		frames,
		remainder: offset < chunk.length ? Buffer.from(chunk.subarray(offset)) : Buffer.alloc(0),
	};
}
