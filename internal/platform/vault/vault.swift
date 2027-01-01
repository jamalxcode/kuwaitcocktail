// Seals secrets so that only this Mac's Secure Enclave can open them.
//
//   Secure Enclave P-256 key  ─┐
//   one-time P-256 key        ─┴ ECDH → HKDF-SHA256 → AES-256-GCM
//
// The enclave's private key never leaves the chip. What is stored is the
// enclave's own encrypted handle to it, which is useless on any other machine.
// It needs no keychain, Touch ID or password; the Mac must have been
// unlocked once since it started, so a long task survives the screen locking.
// The AES key is derived for each operation and never stored.
import CryptoKit
import Foundation

private struct Sealed: Codable {
  var version = 2 // 1 could not be opened while the screen was locked
  var algorithm = "P256-SecureEnclave+HKDF-SHA256+AES-256-GCM"
  let enclaveKey, peer, salt, box: Data
}

private enum Status: Int32 { case ok = 0, noEnclave = 1, failed = 2, damaged = 3 }

private func aesKey(_ s: SharedSecret, salt: Data, label: Data) -> SymmetricKey {
  s.hkdfDerivedSymmetricKey(using: SHA256.self, salt: salt, sharedInfo: label, outputByteCount: 32)
}

private func give(_ d: Data, _ out: UnsafeMutablePointer<UnsafeMutableRawPointer?>, _ n: UnsafeMutablePointer<Int>) {
  let p = UnsafeMutableRawPointer.allocate(byteCount: max(d.count, 1), alignment: 1)
  d.copyBytes(to: p.assumingMemoryBound(to: UInt8.self), count: d.count)
  out.pointee = p
  n.pointee = d.count
}

private func wipe(_ d: inout Data) {
  d.withUnsafeMutableBytes { if let p = $0.baseAddress { memset_s(p, $0.count, 0, $0.count) } }
}

@_cdecl("kcVaultSeal")
public func seal(_ secret: UnsafeRawPointer, _ n: Int, _ label: UnsafeRawPointer, _ labelN: Int,
                 _ out: UnsafeMutablePointer<UnsafeMutableRawPointer?>, _ outN: UnsafeMutablePointer<Int>) -> Int32 {
  guard SecureEnclave.isAvailable else { return Status.noEnclave.rawValue }
  var plain = Data(bytes: secret, count: n)
  defer { wipe(&plain) }
  let label = Data(bytes: label, count: labelN)
  do {
    let access = SecAccessControlCreateWithFlags(nil, kSecAttrAccessibleAfterFirstUnlockThisDeviceOnly, .privateKeyUsage, nil)!
    let enclave = try SecureEnclave.P256.KeyAgreement.PrivateKey(accessControl: access)
    let once = P256.KeyAgreement.PrivateKey()
    let salt = SymmetricKey(size: .bits256).withUnsafeBytes { Data($0) }
    let key = aesKey(try once.sharedSecretFromKeyAgreement(with: enclave.publicKey), salt: salt, label: label)
    let box = try AES.GCM.seal(plain, using: key, authenticating: label)
    let enc = JSONEncoder()
    enc.outputFormatting = [.prettyPrinted, .sortedKeys]
    give(try enc.encode(Sealed(enclaveKey: enclave.dataRepresentation, peer: once.publicKey.x963Representation,
                               salt: salt, box: box.combined!)), out, outN)
    return Status.ok.rawValue
  } catch { return Status.failed.rawValue }
}

@_cdecl("kcVaultOpen")
public func open(_ blob: UnsafeRawPointer, _ n: Int, _ label: UnsafeRawPointer, _ labelN: Int,
                 _ out: UnsafeMutablePointer<UnsafeMutableRawPointer?>, _ outN: UnsafeMutablePointer<Int>) -> Int32 {
  guard SecureEnclave.isAvailable else { return Status.noEnclave.rawValue }
  let label = Data(bytes: label, count: labelN)
  guard let s = try? JSONDecoder().decode(Sealed.self, from: Data(bytes: blob, count: n)), (1...2).contains(s.version),
        let peer = try? P256.KeyAgreement.PublicKey(x963Representation: s.peer),
        let box = try? AES.GCM.SealedBox(combined: s.box) else { return Status.damaged.rawValue }
  do {
    let enclave = try SecureEnclave.P256.KeyAgreement.PrivateKey(dataRepresentation: s.enclaveKey)
    let key = aesKey(try enclave.sharedSecretFromKeyAgreement(with: peer), salt: s.salt, label: label)
    var plain = try AES.GCM.open(box, using: key, authenticating: label)
    defer { wipe(&plain) }
    give(plain, out, outN)
    return Status.ok.rawValue
  } catch { return Status.failed.rawValue }
}

/// Erases and frees a buffer returned by the functions above.
@_cdecl("kcVaultFree")
public func release(_ p: UnsafeMutableRawPointer, _ n: Int) {
  memset_s(p, n, 0, n)
  p.deallocate()
}
