// Rebuild the verified NW-A55 updater with the checksums of this release's archives.
const fs = require("node:fs");
const crypto = require("node:crypto");
const path = require("node:path");

const [reference, output] = process.argv.slice(2);
const format = fs.readFileSync(path.join(__dirname, "../nw-installer/tools/upgtool/upgtools/upg.c"), "utf8");

function setting(pattern) {
    const match = pattern.exec(format);
    if (!match) throw new Error("Missing a Walkman updater format setting");
    return match[1];
}

function aes(data, encrypt, cipher, key, iv) {
    const instance = encrypt ? crypto.createCipheriv(cipher, key, iv) : crypto.createDecipheriv(cipher, key, iv);
    instance.setAutoPadding(false);
    return Buffer.concat([instance.update(data), instance.final()]);
}

const iv = Buffer.from(setting(/g_aes_iv\[17\] = "([^"]+)"/));
const credentials = aes(
    Buffer.from(setting(/\{\s*"nw-a50",\s*true,\s*"([a-f0-9]{64})"/), "hex"),
    false, "aes-128-cbc", Buffer.from(setting(/g_aes_passkey\[17\] = "([^"]+)"/)), iv
);
const key = credentials.subarray(0, 16);
const signature = credentials.subarray(16, 32);
const checksum = (data) => crypto.createHash("md5").update(data).digest();
const archiveHash = (base, name) => crypto.createHash("sha256").update(fs.readFileSync(path.join(base, name))).digest("hex");
const archiveNames = ["userdata.tar.gz", "userdata.uninstaller.tar.gz"];

function unpack(updater) {
    if (!checksum(updater.subarray(16)).equals(updater.subarray(0, 16))) {
        throw new Error("Invalid updater container checksum");
    }
    const header = aes(updater.subarray(16, 48), false, "aes-128-ecb", key, null);
    if (!header.subarray(0, 16).equals(signature) || header.readUInt32LE(16) !== 9) {
        throw new Error("Unexpected NW-A55 updater header");
    }
    const table = aes(updater.subarray(48, 192), false, "aes-128-ecb", key, null);
    const files = [];
    let end = 192;
    for (let index = 0; index < 9; index++) {
        const offset = table.readUInt32LE(index * 16);
        const size = table.readUInt32LE(index * 16 + 4);
        if (offset !== end || size % 16 !== 0 || offset + size > updater.length) {
            throw new Error("Invalid updater component");
        }
        files.push(aes(updater.subarray(offset, offset + size), false, "aes-128-cbc", key, iv));
        end = offset + size;
    }
    if (end !== updater.length) throw new Error("Extra bytes at the end of the updater");
    return { header, table, files };
}

function pack({ header, table, files }) {
    const entries = Buffer.from(table);
    let offset = 48 + entries.length;
    const data = files.map((file, index) => {
        const padded = Buffer.alloc(Math.ceil(file.length / 16) * 16);
        file.copy(padded);
        entries.writeUInt32LE(offset, index * 16);
        entries.writeUInt32LE(padded.length, index * 16 + 4);
        offset += padded.length;
        return aes(padded, true, "aes-128-cbc", key, iv);
    });
    const payload = Buffer.concat([aes(Buffer.concat([header, entries]), true, "aes-128-ecb", key, null), ...data]);
    return Buffer.concat([checksum(payload), payload]);
}

const original = fs.readFileSync(path.join(reference, "stock-stats.UPG"));
const updater = unpack(original);
if (!pack(updater).equals(original)) throw new Error("Reference updater failed round-trip verification");
const script = updater.files[0].toString().replace(/\0+$/, "");
if (script !== fs.readFileSync(path.join(reference, "bootstrap-check.sh"), "utf8").replace(/\r\n/g, "\n")) {
    throw new Error("Reference updater script differs from the verified copy");
}

const originalGate = "    " + archiveNames.map((name) => archiveHash(reference, name)).join("|") + ") ;;";
const releaseGate = "    " + archiveNames.map((name) => archiveHash(output, name)).join("|") + ") ;;";
if (script.split(originalGate).length !== 2) throw new Error("Expected one archive checksum gate");
const updated = script.replace(originalGate, releaseGate);
const rebuilt = pack({ ...updater, files: [Buffer.from(updated), ...updater.files.slice(1)] });
const decoded = unpack(rebuilt);
const decodedScript = decoded.files[0].toString().replace(/\0+$/, "");
if (decodedScript !== updated || !decoded.header.equals(updater.header) ||
    decoded.files.slice(1).some((file, index) => !file.equals(updater.files[index + 1]))) {
    throw new Error("The rebuilt updater changed outside the checksum gate");
}

fs.writeFileSync(path.join(output, "bootstrap-check.sh"), decodedScript);
fs.writeFileSync(path.join(output, "windows", "nw-a50", "NW_WM_FW.UPG"), rebuilt);
console.log("New install and uninstall archives are pinned inside the updater. All other components match.");
