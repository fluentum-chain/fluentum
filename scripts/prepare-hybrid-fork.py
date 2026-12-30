#!/usr/bin/env python3
"""Check the committed CometBFT and Cosmos SDK fork trees.

go.mod replaces those modules with build/forks/cometbft and
build/forks/cosmos-sdk. make prepare checks build/forks/SHA256SUMS.

FLUENTUM_REGENERATE_FORKS=1 copies v0.40.0 and v0.55.1 and applies the
hybrid key patch again. That writes the trees. It does not rewrite the
checksum file. The patch adds one consensus public key field, three
consensus hook variables, and a simulation-signature hook. It does not
change the stock key types. The committed tree also carries the p2p
handshake mode wiring. Regenerate does not replay that wiring.
"""

from __future__ import annotations

import hashlib
import os
import shutil
import subprocess
import sys
from pathlib import Path

COMET = "github.com/cometbft/cometbft@v0.40.0"
SDK = "github.com/cosmos/cosmos-sdk@v0.55.1"
MARKER = "hybrid-ed25519-mldsa65-patch-v1"


def repo_root() -> Path:
    return Path(__file__).resolve().parents[1]


def module_cache() -> Path:
    env = os.environ.copy()
    env.setdefault("GOTOOLCHAIN", "go1.26.12")
    completed = subprocess.run(
        ["go", "env", "GOMODCACHE"],
        check=True,
        capture_output=True,
        text=True,
        env=env,
    )
    return Path(completed.stdout.strip())


def download(module: str) -> None:
    env = os.environ.copy()
    env.setdefault("GOTOOLCHAIN", "go1.26.12")
    subprocess.run(
        ["go", "mod", "download", module],
        check=True,
        cwd="/tmp",
        env=env,
    )


def replace_once(path: Path, old: str, new: str) -> None:
    text = path.read_text(encoding="utf-8")
    count = text.count(old)
    if count != 1:
        raise SystemExit(f"{path}: expected 1 occurrence, found {count} of {old!r}")
    path.write_text(text.replace(old, new, 1), encoding="utf-8")


def copy_tree(src: Path, dst: Path) -> None:
    if dst.exists():
        shutil.rmtree(dst)
    shutil.copytree(src, dst, symlinks=True)
    for dirpath, dirnames, filenames in os.walk(dst):
        os.chmod(dirpath, 0o755)
        for name in filenames:
            os.chmod(Path(dirpath) / name, 0o644)


def patch_comet(root: Path) -> None:
    proto = root / "proto/tendermint/crypto/keys.proto"
    replace_once(
        proto,
        "    bytes secp256k1eth = 5;\n  }\n}",
        "    bytes secp256k1eth = 5;\n"
        "    // hybrid_ed25519_mldsa65 is a scheme-tagged public key.\n"
        "    // The bytes are not raw ML-DSA-65.\n"
        "    bytes hybrid_ed25519_mldsa65 = 6;\n  }\n}",
    )

    pb = root / "proto/tendermint/crypto/keys.pb.go"
    replace_once(
        pb,
        "\t//\t*PublicKey_Secp256K1Eth\n\tSum isPublicKey_Sum `protobuf_oneof:\"sum\"`",
        "\t//\t*PublicKey_Secp256K1Eth\n"
        "\t//\t*PublicKey_HybridEd25519Mldsa65\n"
        "\tSum isPublicKey_Sum `protobuf_oneof:\"sum\"`",
    )
    replace_once(
        pb,
        "type PublicKey_Secp256K1Eth struct {\n"
        "\tSecp256K1Eth []byte `protobuf:\"bytes,5,opt,name=secp256k1eth,proto3,oneof\" json:\"secp256k1eth,omitempty\"`\n"
        "}\n",
        "type PublicKey_Secp256K1Eth struct {\n"
        "\tSecp256K1Eth []byte `protobuf:\"bytes,5,opt,name=secp256k1eth,proto3,oneof\" json:\"secp256k1eth,omitempty\"`\n"
        "}\n"
        "type PublicKey_HybridEd25519Mldsa65 struct {\n"
        "\tHybridEd25519Mldsa65 []byte `protobuf:\"bytes,6,opt,name=hybrid_ed25519_mldsa65,json=hybridEd25519Mldsa65,proto3,oneof\" json:\"hybrid_ed25519_mldsa65,omitempty\"`\n"
        "}\n",
    )
    replace_once(
        pb,
        "func (*PublicKey_Secp256K1Eth) isPublicKey_Sum() {}\n",
        "func (*PublicKey_Secp256K1Eth) isPublicKey_Sum() {}\n"
        "func (*PublicKey_HybridEd25519Mldsa65) isPublicKey_Sum() {}\n",
    )
    replace_once(
        pb,
        "func (m *PublicKey) GetSecp256K1Eth() []byte {\n"
        "\tif x, ok := m.GetSum().(*PublicKey_Secp256K1Eth); ok {\n"
        "\t\treturn x.Secp256K1Eth\n"
        "\t}\n"
        "\treturn nil\n"
        "}\n",
        "func (m *PublicKey) GetSecp256K1Eth() []byte {\n"
        "\tif x, ok := m.GetSum().(*PublicKey_Secp256K1Eth); ok {\n"
        "\t\treturn x.Secp256K1Eth\n"
        "\t}\n"
        "\treturn nil\n"
        "}\n\n"
        "func (m *PublicKey) GetHybridEd25519Mldsa65() []byte {\n"
        "\tif x, ok := m.GetSum().(*PublicKey_HybridEd25519Mldsa65); ok {\n"
        "\t\treturn x.HybridEd25519Mldsa65\n"
        "\t}\n"
        "\treturn nil\n"
        "}\n",
    )
    replace_once(
        pb,
        "\t\t(*PublicKey_Secp256K1Eth)(nil),\n\t}\n",
        "\t\t(*PublicKey_Secp256K1Eth)(nil),\n"
        "\t\t(*PublicKey_HybridEd25519Mldsa65)(nil),\n\t}\n",
    )
    replace_once(
        pb,
        "\t\tcase *PublicKey_Secp256K1Eth:\n\t\t\tthisType = 4\n\t\tdefault:",
        "\t\tcase *PublicKey_Secp256K1Eth:\n\t\t\tthisType = 4\n"
        "\t\tcase *PublicKey_HybridEd25519Mldsa65:\n\t\t\tthisType = 5\n\t\tdefault:",
    )
    replace_once(
        pb,
        "\t\tcase *PublicKey_Secp256K1Eth:\n\t\t\tthat1Type = 4\n\t\tdefault:",
        "\t\tcase *PublicKey_Secp256K1Eth:\n\t\t\tthat1Type = 4\n"
        "\t\tcase *PublicKey_HybridEd25519Mldsa65:\n\t\t\tthat1Type = 5\n\t\tdefault:",
    )
    replace_once(
        pb,
        "func (this *PublicKey) Equal(that interface{}) bool {",
        HYBRID_COMPARE + "\nfunc (this *PublicKey) Equal(that interface{}) bool {",
    )
    replace_once(
        pb,
        "func (m *PublicKey) Marshal() (dAtA []byte, err error) {",
        HYBRID_EQUAL + "\nfunc (m *PublicKey) Marshal() (dAtA []byte, err error) {",
    )
    replace_once(
        pb,
        "func encodeVarintKeys(dAtA []byte, offset int, v uint64) int {",
        HYBRID_MARSHAL + "\nfunc encodeVarintKeys(dAtA []byte, offset int, v uint64) int {",
    )
    replace_once(
        pb,
        "func (m *PublicKey_Secp256K1Eth) Size() (n int) {\n"
        "\tif m == nil {\n"
        "\t\treturn 0\n"
        "\t}\n"
        "\tvar l int\n"
        "\t_ = l\n"
        "\tif m.Secp256K1Eth != nil {\n"
        "\t\tl = len(m.Secp256K1Eth)\n"
        "\t\tn += 1 + l + sovKeys(uint64(l))\n"
        "\t}\n"
        "\treturn n\n"
        "}\n",
        "func (m *PublicKey_Secp256K1Eth) Size() (n int) {\n"
        "\tif m == nil {\n"
        "\t\treturn 0\n"
        "\t}\n"
        "\tvar l int\n"
        "\t_ = l\n"
        "\tif m.Secp256K1Eth != nil {\n"
        "\t\tl = len(m.Secp256K1Eth)\n"
        "\t\tn += 1 + l + sovKeys(uint64(l))\n"
        "\t}\n"
        "\treturn n\n"
        "}\n"
        "func (m *PublicKey_HybridEd25519Mldsa65) Size() (n int) {\n"
        "\tif m == nil {\n"
        "\t\treturn 0\n"
        "\t}\n"
        "\tvar l int\n"
        "\t_ = l\n"
        "\tif m.HybridEd25519Mldsa65 != nil {\n"
        "\t\tl = len(m.HybridEd25519Mldsa65)\n"
        "\t\tn += 1 + l + sovKeys(uint64(l))\n"
        "\t}\n"
        "\treturn n\n"
        "}\n",
    )
    replace_once(
        pb,
        "\t\t\tm.Sum = &PublicKey_Secp256K1Eth{v}\n\t\t\tiNdEx = postIndex\n\t\tdefault:",
        "\t\t\tm.Sum = &PublicKey_Secp256K1Eth{v}\n\t\t\tiNdEx = postIndex\n"
        + UNMARSHAL_CASE
        + "\t\tdefault:",
    )

    codec = root / "crypto/encoding/codec.go"
    replace_once(
        codec,
        "\tjson.RegisterType((*pc.PublicKey_Secp256K1Eth)(nil), \"tendermint.crypto.PublicKey_Secp256K1Eth\")\n}",
        "\tjson.RegisterType((*pc.PublicKey_Secp256K1Eth)(nil), \"tendermint.crypto.PublicKey_Secp256K1Eth\")\n"
        "\tjson.RegisterType((*pc.PublicKey_HybridEd25519Mldsa65)(nil), \"tendermint.crypto.PublicKey_HybridEd25519MlDsa65\")\n}",
    )
    replace_once(
        codec,
        "// PubKeyToProto takes crypto.PubKey and transforms it to a protobuf Pubkey\n",
        HOOK_VARS + "// PubKeyToProto takes crypto.PubKey and transforms it to a protobuf Pubkey\n",
    )
    replace_once(
        codec,
        "\tdefault:\n\t\treturn kp, fmt.Errorf(\"toproto: key type %v is not supported\", k)\n",
        "\tdefault:\n"
        "\t\tif HybridPubKeyToProto != nil {\n"
        "\t\t\tif bz, ok := HybridPubKeyToProto(k); ok {\n"
        "\t\t\t\treturn pc.PublicKey{Sum: &pc.PublicKey_HybridEd25519Mldsa65{HybridEd25519Mldsa65: bz}}, nil\n"
        "\t\t\t}\n"
        "\t\t}\n"
        "\t\treturn kp, fmt.Errorf(\"toproto: key type %v is not supported\", k)\n",
    )
    replace_once(
        codec,
        "\tdefault:\n\t\treturn nil, fmt.Errorf(\"fromproto: key type %v is not supported\", k)\n",
        "\tcase *pc.PublicKey_HybridEd25519Mldsa65:\n"
        "\t\tif HybridPubKeyFromProto == nil {\n"
        "\t\t\treturn nil, fmt.Errorf(\"fromproto: hybrid public key is not registered\")\n"
        "\t\t}\n"
        "\t\treturn HybridPubKeyFromProto(k.HybridEd25519Mldsa65)\n"
        "\tdefault:\n\t\treturn nil, fmt.Errorf(\"fromproto: key type %v is not supported\", k)\n",
    )
    replace_once(
        codec,
        "\tdefault:\n\t\treturn nil, ErrUnsupportedKey{Key: pkType}\n",
        "\tdefault:\n"
        "\t\tif ExtraPubKeyFromTypeAndBytes != nil {\n"
        "\t\t\tif pk, ok, err := ExtraPubKeyFromTypeAndBytes(pkType, bytes); ok {\n"
        "\t\t\t\treturn pk, err\n"
        "\t\t\t}\n"
        "\t\t}\n"
        "\t\tif HybridPubKeyFromProto != nil && HybridKeyType != \"\" && pkType == HybridKeyType {\n"
        "\t\t\treturn HybridPubKeyFromProto(bytes)\n"
        "\t\t}\n"
        "\t\treturn nil, ErrUnsupportedKey{Key: pkType}\n",
    )

    signer = root / "privval/signer_endpoint.go"
    replace_once(
        signer,
        "var maxRemoteSignerMsgSize = types.MaxVoteExtensionSize + 2*types.MaxSignatureSize + 1024",
        "func maxRemoteSignerMsgSize() int {\n\treturn types.MaxVoteExtensionSize + 2*types.MaxSignatureSize + 1024\n}",
    )
    replace_once(
        signer,
        "protoio.NewDelimitedReader(se.conn, maxRemoteSignerMsgSize)",
        "protoio.NewDelimitedReader(se.conn, maxRemoteSignerMsgSize())",
    )
    (root / "HYBRID_PATCH.txt").write_text(MARKER + "\n", encoding="utf-8")


def patch_sdk(root: Path) -> None:
    cmt = root / "crypto/codec/cmt.go"
    replace_once(
        cmt,
        "// FromCmtProtoPublicKey converts a CMT's cmtprotocrypto.PublicKey into our own PubKey.\n"
        "func FromCmtProtoPublicKey(protoPk cmtprotocrypto.PublicKey) (cryptotypes.PubKey, error) {\n"
        "\tswitch protoPk := protoPk.Sum.(type) {\n",
        SDK_HOOKS
        + "// FromCmtProtoPublicKey converts a CMT's cmtprotocrypto.PublicKey into our own PubKey.\n"
        "func FromCmtProtoPublicKey(protoPk cmtprotocrypto.PublicKey) (cryptotypes.PubKey, error) {\n"
        "\tif ExtraFromCmtProto != nil {\n"
        "\t\tif converted, ok, err := ExtraFromCmtProto(protoPk); ok || err != nil {\n"
        "\t\t\treturn converted, err\n"
        "\t\t}\n"
        "\t}\n"
        "\tswitch protoPk := protoPk.Sum.(type) {\n",
    )
    replace_once(
        cmt,
        "func ToCmtProtoPublicKey(pk cryptotypes.PubKey) (cmtprotocrypto.PublicKey, error) {\n"
        "\tswitch pk := pk.(type) {\n",
        "func ToCmtProtoPublicKey(pk cryptotypes.PubKey) (cmtprotocrypto.PublicKey, error) {\n"
        "\tif ExtraToCmtProto != nil {\n"
        "\t\tif converted, ok, err := ExtraToCmtProto(pk); ok || err != nil {\n"
        "\t\t\treturn converted, err\n"
        "\t\t}\n"
        "\t}\n"
        "\tswitch pk := pk.(type) {\n",
    )

    utils = root / "x/genutil/utils.go"
    replace_once(
        utils,
        "func generateValidatorPrivKey(keyType, mnemonic string) (cmtcrypto.PrivKey, error) {\n",
        "// ExtraValidatorPrivKey handles a consensus key type this file does not know.\n"
        "// ok is false when keyType is not handled. err is returned to the caller when ok is true.\n"
        "var ExtraValidatorPrivKey func(keyType, mnemonic string) (cmtcrypto.PrivKey, bool, error)\n\n"
        "func generateValidatorPrivKey(keyType, mnemonic string) (cmtcrypto.PrivKey, error) {\n",
    )
    replace_once(
        utils,
        "\tdefault:\n\t\treturn nil, fmt.Errorf(\"unsupported validator consensus key type %q\", keyType)\n",
        "\tdefault:\n"
        "\t\tif ExtraValidatorPrivKey != nil {\n"
        "\t\t\tpk, ok, err := ExtraValidatorPrivKey(keyType, mnemonic)\n"
        "\t\t\tif err != nil {\n"
        "\t\t\t\treturn nil, err\n"
        "\t\t\t}\n"
        "\t\t\tif ok {\n"
        "\t\t\t\treturn pk, nil\n"
        "\t\t\t}\n"
        "\t\t}\n"
        "\t\treturn nil, fmt.Errorf(\"unsupported validator consensus key type %q\", keyType)\n",
    )
    basic = root / "x/auth/ante/basic.go"
    replace_once(
        basic,
        "// ConsumeTxSizeGasDecorator will take in parameters and consume gas proportional\n",
        "// SimulationSignature supplies the signature bytes amino-encoded when pricing\n"
        "// an incomplete signature. The application sets it for a key whose signature is\n"
        "// larger than the 64-byte secp256k1 placeholder. A nil function or an empty\n"
        "// result keeps that placeholder.\n"
        "var SimulationSignature func(pubkey cryptotypes.PubKey) []byte\n\n"
        "// ConsumeTxSizeGasDecorator will take in parameters and consume gas proportional\n",
    )
    replace_once(
        basic,
        "\t\t\t// use stdsignature to mock the size of a full signature\n"
        "\t\t\tsimSig := legacytx.StdSignature{ //nolint:staticcheck // SA1019: legacytx.StdSignature is deprecated\n"
        "\t\t\t\tSignature: simSecp256k1Sig[:],\n"
        "\t\t\t\tPubKey:    pubkey,\n"
        "\t\t\t}\n",
        "\t\t\t// use stdsignature to mock the size of a full signature.\n"
        "\t\t\t// SimulationSignature lets the application price a larger signature.\n"
        "\t\t\tsignature := simSecp256k1Sig[:]\n"
        "\t\t\tif SimulationSignature != nil {\n"
        "\t\t\t\tif sized := SimulationSignature(pubkey); len(sized) > 0 {\n"
        "\t\t\t\t\tsignature = sized\n"
        "\t\t\t\t}\n"
        "\t\t\t}\n"
        "\t\t\tsimSig := legacytx.StdSignature{ //nolint:staticcheck // SA1019: legacytx.StdSignature is deprecated\n"
        "\t\t\t\tSignature: signature,\n"
        "\t\t\t\tPubKey:    pubkey,\n"
        "\t\t\t}\n",
    )
    (root / "HYBRID_PATCH.txt").write_text(MARKER + "\n", encoding="utf-8")


HYBRID_COMPARE = """
func (this *PublicKey_HybridEd25519Mldsa65) Compare(that interface{}) int {
	if that == nil {
		if this == nil {
			return 0
		}
		return 1
	}

	that1, ok := that.(*PublicKey_HybridEd25519Mldsa65)
	if !ok {
		that2, ok := that.(PublicKey_HybridEd25519Mldsa65)
		if ok {
			that1 = &that2
		} else {
			return 1
		}
	}
	if that1 == nil {
		if this == nil {
			return 0
		}
		return 1
	} else if this == nil {
		return -1
	}
	if c := bytes.Compare(this.HybridEd25519Mldsa65, that1.HybridEd25519Mldsa65); c != 0 {
		return c
	}
	return 0
}
"""

HYBRID_EQUAL = """
func (this *PublicKey_HybridEd25519Mldsa65) Equal(that interface{}) bool {
	if that == nil {
		return this == nil
	}

	that1, ok := that.(*PublicKey_HybridEd25519Mldsa65)
	if !ok {
		that2, ok := that.(PublicKey_HybridEd25519Mldsa65)
		if ok {
			that1 = &that2
		} else {
			return false
		}
	}
	if that1 == nil {
		return this == nil
	} else if this == nil {
		return false
	}
	if !bytes.Equal(this.HybridEd25519Mldsa65, that1.HybridEd25519Mldsa65) {
		return false
	}
	return true
}
"""

HYBRID_MARSHAL = """
func (m *PublicKey_HybridEd25519Mldsa65) MarshalTo(dAtA []byte) (int, error) {
	size := m.Size()
	return m.MarshalToSizedBuffer(dAtA[:size])
}

func (m *PublicKey_HybridEd25519Mldsa65) MarshalToSizedBuffer(dAtA []byte) (int, error) {
	i := len(dAtA)
	if m.HybridEd25519Mldsa65 != nil {
		i -= len(m.HybridEd25519Mldsa65)
		copy(dAtA[i:], m.HybridEd25519Mldsa65)
		i = encodeVarintKeys(dAtA, i, uint64(len(m.HybridEd25519Mldsa65)))
		i--
		dAtA[i] = 0x32
	}
	return len(dAtA) - i, nil
}
"""

UNMARSHAL_CASE = """
		case 6:
			if wireType != 2 {
				return fmt.Errorf("proto: wrong wireType = %d for field HybridEd25519Mldsa65", wireType)
			}
			var byteLen int
			for shift := uint(0); ; shift += 7 {
				if shift >= 64 {
					return ErrIntOverflowKeys
				}
				if iNdEx >= l {
					return io.ErrUnexpectedEOF
				}
				b := dAtA[iNdEx]
				iNdEx++
				byteLen |= int(b&0x7F) << shift
				if b < 0x80 {
					break
				}
			}
			if byteLen < 0 {
				return ErrInvalidLengthKeys
			}
			postIndex := iNdEx + byteLen
			if postIndex < 0 {
				return ErrInvalidLengthKeys
			}
			if postIndex > l {
				return io.ErrUnexpectedEOF
			}
			v := make([]byte, postIndex-iNdEx)
			copy(v, dAtA[iNdEx:postIndex])
			m.Sum = &PublicKey_HybridEd25519Mldsa65{v}
			iNdEx = postIndex
"""

HOOK_VARS = """
// HybridPubKeyToProto packs an application consensus public key.
// ok is false for every stock key type.
var HybridPubKeyToProto func(k crypto.PubKey) (bz []byte, ok bool)

// HybridPubKeyFromProto parses the packed hybrid consensus public key.
var HybridPubKeyFromProto func(bz []byte) (crypto.PubKey, error)

// HybridKeyType is the ABCI name of the hybrid consensus key.
var HybridKeyType string

// ExtraPubKeyFromTypeAndBytes builds an application consensus public key
// from an ABCI type name and raw bytes. ok is false when this hook does
// not handle pkType. Remote signers and KMS tools that call
// PubKeyFromTypeAndBytes use this path for scheme-tagged keys whose type
// name is not HybridKeyType.
var ExtraPubKeyFromTypeAndBytes func(pkType string, bz []byte) (pk crypto.PubKey, ok bool, err error)

"""

SDK_HOOKS = """
// ExtraToCmtProto converts an application public key the stock switch does not know.
// ok is false when the key is not handled here.
var ExtraToCmtProto func(pk cryptotypes.PubKey) (cmtprotocrypto.PublicKey, bool, error)

// ExtraFromCmtProto converts a CometBFT public key the stock switch does not know.
var ExtraFromCmtProto func(pk cmtprotocrypto.PublicKey) (cryptotypes.PubKey, bool, error)

"""


def fork_root(root: Path) -> Path:
    return root / "build" / "forks"


def manifest_lines(root: Path) -> list[str]:
    lines = []
    base = fork_root(root)
    for label in ("cometbft", "cosmos-sdk"):
        tree = base / label
        for dirpath, dirnames, filenames in os.walk(tree):
            dirnames[:] = sorted(name for name in dirnames if name != ".git")
            for name in sorted(filenames):
                if name == "SHA256SUMS":
                    continue
                path = Path(dirpath) / name
                digest = hashlib.sha256(path.read_bytes()).hexdigest()
                rel = path.relative_to(base).as_posix()
                lines.append(f"{digest}  {rel}")
    return lines


def verify(root: Path) -> None:
    sums = fork_root(root) / "SHA256SUMS"
    if not sums.is_file():
        raise SystemExit("prepare-hybrid-fork: missing build/forks/SHA256SUMS")
    want = [line for line in sums.read_text(encoding="utf-8").splitlines() if line.strip()]
    got = manifest_lines(root)
    if want != got:
        raise SystemExit("prepare-hybrid-fork: fork tree hash mismatch")
    print(f"prepare-hybrid-fork: {len(got)} files match SHA256SUMS")


def regenerate(root: Path) -> None:
    build = root / "build"
    build.mkdir(exist_ok=True)
    forks = fork_root(root)
    forks.mkdir(parents=True, exist_ok=True)
    comet_dst = forks / "cometbft"
    sdk_dst = forks / "cosmos-sdk"
    cache = module_cache()
    for module, folder in ((COMET, "github.com/cometbft/cometbft@v0.40.0"), (SDK, "github.com/cosmos/cosmos-sdk@v0.55.1")):
        src = cache / folder
        if not src.is_dir():
            print("prepare-hybrid-fork: downloading", module)
            download(module)
        if not src.is_dir():
            raise SystemExit(f"missing module {src}")

    print("prepare-hybrid-fork: copying cometbft")
    copy_tree(cache / "github.com/cometbft/cometbft@v0.40.0", comet_dst)
    print("prepare-hybrid-fork: copying cosmos-sdk")
    copy_tree(cache / "github.com/cosmos/cosmos-sdk@v0.55.1", sdk_dst)
    patch_comet(comet_dst)
    patch_sdk(sdk_dst)
    print("prepare-hybrid-fork: patched; review build/forks/SHA256SUMS before committing")


def main() -> int:
    root = repo_root()
    if os.environ.get("FLUENTUM_REGENERATE_FORKS") == "1":
        regenerate(root)
        return 0
    verify(root)
    return 0


if __name__ == "__main__":
    sys.exit(main())
