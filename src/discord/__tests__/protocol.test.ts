import { describe, expect, it } from "vitest";
import { DISCORD_IPC_OPCODE } from "../../types/discord.ts";
import { getDiscordIpcPaths } from "../client.ts";
import { decodeIpcFrames, encodeIpcFrame } from "../protocol.ts";

describe("Discord IPC protocol", () => {
	it("encodes and decodes a single frame", () => {
		const encoded = encodeIpcFrame(DISCORD_IPC_OPCODE.HANDSHAKE, {
			v: 1,
			client_id: "123456789",
		});

		const decoded = decodeIpcFrames(encoded);
		expect(decoded.remainder.length).toBe(0);
		expect(decoded.frames).toEqual([
			{
				opcode: DISCORD_IPC_OPCODE.HANDSHAKE,
				payload: {
					v: 1,
					client_id: "123456789",
				},
			},
		]);
	});

	it("handles multiple frames and trailing partial chunks", () => {
		const first = encodeIpcFrame(DISCORD_IPC_OPCODE.PING, { nonce: "a" });
		const second = encodeIpcFrame(DISCORD_IPC_OPCODE.FRAME, { evt: "READY" });
		const partial = second.subarray(0, 10);

		const combined = Buffer.concat([first, partial]);
		const pass1 = decodeIpcFrames(combined);

		expect(pass1.frames).toHaveLength(1);
		expect(pass1.frames[0]?.opcode).toBe(DISCORD_IPC_OPCODE.PING);
		expect(pass1.remainder.length).toBe(10);

		const completed = Buffer.concat([pass1.remainder, second.subarray(10)]);
		const pass2 = decodeIpcFrames(completed);

		expect(pass2.frames).toHaveLength(1);
		expect(pass2.frames[0]?.payload).toEqual({ evt: "READY" });
		expect(pass2.remainder.length).toBe(0);
	});

	it("rejects frames with unknown opcodes", () => {
		const body = Buffer.from("{}", "utf8");
		const header = Buffer.alloc(8);
		header.writeInt32LE(99, 0);
		header.writeInt32LE(body.length, 4);

		expect(() => decodeIpcFrames(Buffer.concat([header, body]))).toThrow(
			"Unknown Discord IPC opcode: 99",
		);
	});

	it("generates platform-appropriate IPC socket paths", () => {
		const winPaths = getDiscordIpcPaths("win32", {});
		expect(winPaths).toHaveLength(10);
		expect(winPaths[0]).toBe("\\\\?\\pipe\\discord-ipc-0");

		const macPaths = getDiscordIpcPaths("darwin", { TMPDIR: "/var/folders/tmp/" });
		expect(macPaths[0]).toBe("/var/folders/tmp/discord-ipc-0");
		expect(macPaths).toContain("/tmp/discord-ipc-0");
	});
});
