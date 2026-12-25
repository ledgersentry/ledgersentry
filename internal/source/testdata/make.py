"""Writes vectors.json with the official Python SDK (pip install stellar-sdk).

The Go code is compared with these values, so that both would have to make the
same mistake for a wrong reading to go unnoticed.
"""
import json, pathlib
from stellar_sdk import Asset, Network, StrKey, scval, xdr

acc = [StrKey.encode_ed25519_public_key(bytes([n]) * 32) for n in (1, 2, 3)]
contract = StrKey.encode_contract(bytes([9]) * 32)
usdc, long = Asset("USDC", acc[2]), Asset("LONGTOKEN", acc[2])
account = lambda a: xdr.AccountID(xdr.PublicKey(xdr.PublicKeyType.PUBLIC_KEY_TYPE_ED25519, xdr.Uint256(StrKey.decode_ed25519_public_key(a))))


def trust_key(asset, who):
    return xdr.LedgerKey(xdr.LedgerEntryType.TRUSTLINE, trust_line=xdr.LedgerKeyTrustLine(account(who), asset.to_trust_line_asset_xdr_object()))


def trust_entry(asset, who, balance):
    return xdr.LedgerEntryData(xdr.LedgerEntryType.TRUSTLINE, trust_line=xdr.TrustLineEntry(
        account(who), asset.to_trust_line_asset_xdr_object(), xdr.Int64(balance), xdr.Int64(2**63 - 1), xdr.Uint32(1), xdr.TrustLineEntryExt(0)))


def data(asset, who, balance=None):
    home = scval.to_address(asset.contract_id(Network.PUBLIC_NETWORK_PASSPHRASE)).address
    key = scval.to_vec([scval.to_symbol("Balance"), scval.to_address(who)])
    keep = xdr.ContractDataDurability.PERSISTENT
    if balance is None:
        return xdr.LedgerKey(xdr.LedgerEntryType.CONTRACT_DATA, contract_data=xdr.LedgerKeyContractData(home, key, keep))
    value = scval.to_map({scval.to_symbol("amount"): scval.to_int128(balance), scval.to_symbol("authorized"): scval.to_bool(True), scval.to_symbol("clawback"): scval.to_bool(False)})
    return xdr.LedgerEntryData(xdr.LedgerEntryType.CONTRACT_DATA, contract_data=xdr.ContractDataEntry(xdr.ExtensionPoint(0), home, key, keep, value))


def address(kind, **kw):
    return xdr.SCVal(xdr.SCValType.SCV_ADDRESS, address=xdr.SCAddress(kind, **kw))


pool = address(xdr.SCAddressType.SC_ADDRESS_TYPE_LIQUIDITY_POOL, liquidity_pool_id=xdr.PoolID(xdr.Hash(bytes([7]) * 32)))
claim = address(xdr.SCAddressType.SC_ADDRESS_TYPE_CLAIMABLE_BALANCE, claimable_balance_id=xdr.ClaimableBalanceID(
    xdr.ClaimableBalanceIDType.CLAIMABLE_BALANCE_ID_TYPE_V0, v0=xdr.Hash(bytes([8]) * 32)))
name = scval.to_string("USDC:" + acc[2])
big = 2**100 + 7
muxed = scval.to_map({scval.to_symbol("amount"): scval.to_int128(55), scval.to_symbol("to_muxed_id"): scval.to_uint64(4)})


def event(topics, value):
    return {"topic": [t.to_xdr() for t in topics], "value": value.to_xdr()}


out = {
    "accounts": acc, "contract": contract,
    "pool": StrKey.encode_liquidity_pool(bytes([7]) * 32),
    "claimable": StrKey.encode_claimable_balance(bytes([0]) + bytes([8]) * 32),
    "asset_contract": usdc.contract_id(Network.PUBLIC_NETWORK_PASSPHRASE),
    "long_asset_contract": long.contract_id(Network.PUBLIC_NETWORK_PASSPHRASE),
    "account_key": trust_key(usdc, acc[0]).to_xdr(), "account_entry_500": trust_entry(usdc, acc[0], 500).to_xdr(),
    "account_2_entry_40": trust_entry(usdc, acc[1], 40).to_xdr(),
    "long_account_key": trust_key(long, acc[0]).to_xdr(),
    "contract_key": data(usdc, contract).to_xdr(), "contract_entry_big": data(usdc, contract, big).to_xdr(), "big": str(big),
    "events": {
        "transfer": event([scval.to_symbol("transfer"), scval.to_address(acc[0]), scval.to_address(contract), name], scval.to_int128(12)),
        "transfer_muxed": event([scval.to_symbol("transfer"), scval.to_address(acc[0]), scval.to_address(acc[1]), name], muxed),
        "to_pool": event([scval.to_symbol("transfer"), scval.to_address(acc[0]), pool, name], scval.to_int128(3)),
        "to_claimable": event([scval.to_symbol("transfer"), scval.to_address(acc[0]), claim, name], scval.to_int128(4)),
        "mint": event([scval.to_symbol("mint"), scval.to_address(acc[0]), name], scval.to_int128(100)),
        "burn": event([scval.to_symbol("burn"), scval.to_address(acc[0]), name], scval.to_int128(1)),
        "clawback": event([scval.to_symbol("clawback"), scval.to_address(acc[0]), name], scval.to_int128(2)),
        "old_mint": event([scval.to_symbol("mint"), scval.to_address(acc[2]), scval.to_address(acc[0]), name], scval.to_int128(100)),
        "authorize": event([scval.to_symbol("set_authorized"), scval.to_address(acc[0]), name], scval.to_bool(True)),
        "unknown": event([scval.to_symbol("rebase"), name], scval.to_int128(1)),
        "negative": event([scval.to_symbol("mint"), scval.to_address(acc[0]), name], scval.to_int128(-1)),
    },
}
pathlib.Path(__file__).with_name("vectors.json").write_text(json.dumps(out, indent=1) + "\n")
