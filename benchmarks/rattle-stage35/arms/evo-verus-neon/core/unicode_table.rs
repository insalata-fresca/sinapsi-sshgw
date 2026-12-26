// Generated from rattle-stage1-unicode15-lower.tsv
// SHA-256: 9a0541cc6e233161dc4c36bd5b93159eab8c3016640be836b42258c1c0d3b1bf
use vstd::prelude::*;

verus! {

#[verifier::opaque]
pub open spec fn lower_chunk_0(u: u16) -> u16 {
    if 0x00C0u16 <= u && u <= 0x00D6u16 {
        (u + 0x0020) as u16
    } else if 0x00D8u16 <= u && u <= 0x00DEu16 {
        (u + 0x0020) as u16
    } else if 0x0100u16 <= u && u <= 0x012Eu16 && u % 2 == 0 {
        (u + 0x0001) as u16
    } else if 0x0132u16 <= u && u <= 0x0136u16 && u % 2 == 0 {
        (u + 0x0001) as u16
    } else if 0x0139u16 <= u && u <= 0x0147u16 && u % 2 == 1 {
        (u + 0x0001) as u16
    } else if 0x014Au16 <= u && u <= 0x0176u16 && u % 2 == 0 {
        (u + 0x0001) as u16
    } else if u == 0x0178u16 {
        (u - 0x0079) as u16
    } else if 0x0179u16 <= u && u <= 0x017Du16 && u % 2 == 1 {
        (u + 0x0001) as u16
    } else if u == 0x0181u16 {
        (u + 0x00D2) as u16
    } else if 0x0182u16 <= u && u <= 0x0184u16 && u % 2 == 0 {
        (u + 0x0001) as u16
    } else if u == 0x0186u16 {
        (u + 0x00CE) as u16
    } else if u == 0x0187u16 {
        (u + 0x0001) as u16
    } else if 0x0189u16 <= u && u <= 0x018Au16 {
        (u + 0x00CD) as u16
    } else if u == 0x018Bu16 {
        (u + 0x0001) as u16
    } else if u == 0x018Eu16 {
        (u + 0x004F) as u16
    } else if u == 0x018Fu16 {
        (u + 0x00CA) as u16
    } else if u == 0x0190u16 {
        (u + 0x00CB) as u16
    } else if u == 0x0191u16 {
        (u + 0x0001) as u16
    } else if u == 0x0193u16 {
        (u + 0x00CD) as u16
    } else if u == 0x0194u16 {
        (u + 0x00CF) as u16
    } else if u == 0x0196u16 {
        (u + 0x00D3) as u16
    } else if u == 0x0197u16 {
        (u + 0x00D1) as u16
    } else if u == 0x0198u16 {
        (u + 0x0001) as u16
    } else if u == 0x019Cu16 {
        (u + 0x00D3) as u16
    } else if u == 0x019Du16 {
        (u + 0x00D5) as u16
    } else if u == 0x019Fu16 {
        (u + 0x00D6) as u16
    } else if 0x01A0u16 <= u && u <= 0x01A4u16 && u % 2 == 0 {
        (u + 0x0001) as u16
    } else if u == 0x01A6u16 {
        (u + 0x00DA) as u16
    } else if u == 0x01A7u16 {
        (u + 0x0001) as u16
    } else if u == 0x01A9u16 {
        (u + 0x00DA) as u16
    } else {
        u
    }
}

fn lower_chunk_0_exec(u: u16) -> (r: u16)
    ensures r == lower_chunk_0(u),
{
    proof { reveal(lower_chunk_0); }
    if 0x00C0u16 <= u && u <= 0x00D6u16 {
        (u + 0x0020u16)
    } else if 0x00D8u16 <= u && u <= 0x00DEu16 {
        (u + 0x0020u16)
    } else if 0x0100u16 <= u && u <= 0x012Eu16 && u % 2 == 0 {
        (u + 0x0001u16)
    } else if 0x0132u16 <= u && u <= 0x0136u16 && u % 2 == 0 {
        (u + 0x0001u16)
    } else if 0x0139u16 <= u && u <= 0x0147u16 && u % 2 == 1 {
        (u + 0x0001u16)
    } else if 0x014Au16 <= u && u <= 0x0176u16 && u % 2 == 0 {
        (u + 0x0001u16)
    } else if u == 0x0178u16 {
        (u - 0x0079u16)
    } else if 0x0179u16 <= u && u <= 0x017Du16 && u % 2 == 1 {
        (u + 0x0001u16)
    } else if u == 0x0181u16 {
        (u + 0x00D2u16)
    } else if 0x0182u16 <= u && u <= 0x0184u16 && u % 2 == 0 {
        (u + 0x0001u16)
    } else if u == 0x0186u16 {
        (u + 0x00CEu16)
    } else if u == 0x0187u16 {
        (u + 0x0001u16)
    } else if 0x0189u16 <= u && u <= 0x018Au16 {
        (u + 0x00CDu16)
    } else if u == 0x018Bu16 {
        (u + 0x0001u16)
    } else if u == 0x018Eu16 {
        (u + 0x004Fu16)
    } else if u == 0x018Fu16 {
        (u + 0x00CAu16)
    } else if u == 0x0190u16 {
        (u + 0x00CBu16)
    } else if u == 0x0191u16 {
        (u + 0x0001u16)
    } else if u == 0x0193u16 {
        (u + 0x00CDu16)
    } else if u == 0x0194u16 {
        (u + 0x00CFu16)
    } else if u == 0x0196u16 {
        (u + 0x00D3u16)
    } else if u == 0x0197u16 {
        (u + 0x00D1u16)
    } else if u == 0x0198u16 {
        (u + 0x0001u16)
    } else if u == 0x019Cu16 {
        (u + 0x00D3u16)
    } else if u == 0x019Du16 {
        (u + 0x00D5u16)
    } else if u == 0x019Fu16 {
        (u + 0x00D6u16)
    } else if 0x01A0u16 <= u && u <= 0x01A4u16 && u % 2 == 0 {
        (u + 0x0001u16)
    } else if u == 0x01A6u16 {
        (u + 0x00DAu16)
    } else if u == 0x01A7u16 {
        (u + 0x0001u16)
    } else if u == 0x01A9u16 {
        (u + 0x00DAu16)
    } else {
        u
    }
}

#[verifier::opaque]
pub open spec fn lower_chunk_1(u: u16) -> u16 {
    if u == 0x01ACu16 {
        (u + 0x0001) as u16
    } else if u == 0x01AEu16 {
        (u + 0x00DA) as u16
    } else if u == 0x01AFu16 {
        (u + 0x0001) as u16
    } else if 0x01B1u16 <= u && u <= 0x01B2u16 {
        (u + 0x00D9) as u16
    } else if 0x01B3u16 <= u && u <= 0x01B5u16 && u % 2 == 1 {
        (u + 0x0001) as u16
    } else if u == 0x01B7u16 {
        (u + 0x00DB) as u16
    } else if u == 0x01B8u16 {
        (u + 0x0001) as u16
    } else if u == 0x01BCu16 {
        (u + 0x0001) as u16
    } else if u == 0x01C4u16 {
        (u + 0x0002) as u16
    } else if u == 0x01C5u16 {
        (u + 0x0001) as u16
    } else if u == 0x01C7u16 {
        (u + 0x0002) as u16
    } else if u == 0x01C8u16 {
        (u + 0x0001) as u16
    } else if u == 0x01CAu16 {
        (u + 0x0002) as u16
    } else if 0x01CBu16 <= u && u <= 0x01DBu16 && u % 2 == 1 {
        (u + 0x0001) as u16
    } else if 0x01DEu16 <= u && u <= 0x01EEu16 && u % 2 == 0 {
        (u + 0x0001) as u16
    } else if u == 0x01F1u16 {
        (u + 0x0002) as u16
    } else if 0x01F2u16 <= u && u <= 0x01F4u16 && u % 2 == 0 {
        (u + 0x0001) as u16
    } else if u == 0x01F6u16 {
        (u - 0x0061) as u16
    } else if u == 0x01F7u16 {
        (u - 0x0038) as u16
    } else if 0x01F8u16 <= u && u <= 0x021Eu16 && u % 2 == 0 {
        (u + 0x0001) as u16
    } else if u == 0x0220u16 {
        (u - 0x0082) as u16
    } else if 0x0222u16 <= u && u <= 0x0232u16 && u % 2 == 0 {
        (u + 0x0001) as u16
    } else if u == 0x023Au16 {
        (u + 0x2A2B) as u16
    } else if u == 0x023Bu16 {
        (u + 0x0001) as u16
    } else if u == 0x023Du16 {
        (u - 0x00A3) as u16
    } else if u == 0x023Eu16 {
        (u + 0x2A28) as u16
    } else if u == 0x0241u16 {
        (u + 0x0001) as u16
    } else if u == 0x0243u16 {
        (u - 0x00C3) as u16
    } else if u == 0x0244u16 {
        (u + 0x0045) as u16
    } else if u == 0x0245u16 {
        (u + 0x0047) as u16
    } else {
        u
    }
}

fn lower_chunk_1_exec(u: u16) -> (r: u16)
    ensures r == lower_chunk_1(u),
{
    proof { reveal(lower_chunk_1); }
    if u == 0x01ACu16 {
        (u + 0x0001u16)
    } else if u == 0x01AEu16 {
        (u + 0x00DAu16)
    } else if u == 0x01AFu16 {
        (u + 0x0001u16)
    } else if 0x01B1u16 <= u && u <= 0x01B2u16 {
        (u + 0x00D9u16)
    } else if 0x01B3u16 <= u && u <= 0x01B5u16 && u % 2 == 1 {
        (u + 0x0001u16)
    } else if u == 0x01B7u16 {
        (u + 0x00DBu16)
    } else if u == 0x01B8u16 {
        (u + 0x0001u16)
    } else if u == 0x01BCu16 {
        (u + 0x0001u16)
    } else if u == 0x01C4u16 {
        (u + 0x0002u16)
    } else if u == 0x01C5u16 {
        (u + 0x0001u16)
    } else if u == 0x01C7u16 {
        (u + 0x0002u16)
    } else if u == 0x01C8u16 {
        (u + 0x0001u16)
    } else if u == 0x01CAu16 {
        (u + 0x0002u16)
    } else if 0x01CBu16 <= u && u <= 0x01DBu16 && u % 2 == 1 {
        (u + 0x0001u16)
    } else if 0x01DEu16 <= u && u <= 0x01EEu16 && u % 2 == 0 {
        (u + 0x0001u16)
    } else if u == 0x01F1u16 {
        (u + 0x0002u16)
    } else if 0x01F2u16 <= u && u <= 0x01F4u16 && u % 2 == 0 {
        (u + 0x0001u16)
    } else if u == 0x01F6u16 {
        (u - 0x0061u16)
    } else if u == 0x01F7u16 {
        (u - 0x0038u16)
    } else if 0x01F8u16 <= u && u <= 0x021Eu16 && u % 2 == 0 {
        (u + 0x0001u16)
    } else if u == 0x0220u16 {
        (u - 0x0082u16)
    } else if 0x0222u16 <= u && u <= 0x0232u16 && u % 2 == 0 {
        (u + 0x0001u16)
    } else if u == 0x023Au16 {
        (u + 0x2A2Bu16)
    } else if u == 0x023Bu16 {
        (u + 0x0001u16)
    } else if u == 0x023Du16 {
        (u - 0x00A3u16)
    } else if u == 0x023Eu16 {
        (u + 0x2A28u16)
    } else if u == 0x0241u16 {
        (u + 0x0001u16)
    } else if u == 0x0243u16 {
        (u - 0x00C3u16)
    } else if u == 0x0244u16 {
        (u + 0x0045u16)
    } else if u == 0x0245u16 {
        (u + 0x0047u16)
    } else {
        u
    }
}

#[verifier::opaque]
pub open spec fn lower_chunk_2(u: u16) -> u16 {
    if 0x0246u16 <= u && u <= 0x024Eu16 && u % 2 == 0 {
        (u + 0x0001) as u16
    } else if 0x0370u16 <= u && u <= 0x0372u16 && u % 2 == 0 {
        (u + 0x0001) as u16
    } else if u == 0x0376u16 {
        (u + 0x0001) as u16
    } else if u == 0x037Fu16 {
        (u + 0x0074) as u16
    } else if u == 0x0386u16 {
        (u + 0x0026) as u16
    } else if 0x0388u16 <= u && u <= 0x038Au16 {
        (u + 0x0025) as u16
    } else if u == 0x038Cu16 {
        (u + 0x0040) as u16
    } else if 0x038Eu16 <= u && u <= 0x038Fu16 {
        (u + 0x003F) as u16
    } else if 0x0391u16 <= u && u <= 0x03A1u16 {
        (u + 0x0020) as u16
    } else if 0x03A3u16 <= u && u <= 0x03ABu16 {
        (u + 0x0020) as u16
    } else if u == 0x03CFu16 {
        (u + 0x0008) as u16
    } else if 0x03D8u16 <= u && u <= 0x03EEu16 && u % 2 == 0 {
        (u + 0x0001) as u16
    } else if u == 0x03F4u16 {
        (u - 0x003C) as u16
    } else if u == 0x03F7u16 {
        (u + 0x0001) as u16
    } else if u == 0x03F9u16 {
        (u - 0x0007) as u16
    } else if u == 0x03FAu16 {
        (u + 0x0001) as u16
    } else if 0x03FDu16 <= u && u <= 0x03FFu16 {
        (u - 0x0082) as u16
    } else if 0x0400u16 <= u && u <= 0x040Fu16 {
        (u + 0x0050) as u16
    } else if 0x0410u16 <= u && u <= 0x042Fu16 {
        (u + 0x0020) as u16
    } else if 0x0460u16 <= u && u <= 0x0480u16 && u % 2 == 0 {
        (u + 0x0001) as u16
    } else if 0x048Au16 <= u && u <= 0x04BEu16 && u % 2 == 0 {
        (u + 0x0001) as u16
    } else if u == 0x04C0u16 {
        (u + 0x000F) as u16
    } else if 0x04C1u16 <= u && u <= 0x04CDu16 && u % 2 == 1 {
        (u + 0x0001) as u16
    } else if 0x04D0u16 <= u && u <= 0x052Eu16 && u % 2 == 0 {
        (u + 0x0001) as u16
    } else if 0x0531u16 <= u && u <= 0x0556u16 {
        (u + 0x0030) as u16
    } else if 0x10A0u16 <= u && u <= 0x10C5u16 {
        (u + 0x1C60) as u16
    } else if u == 0x10C7u16 {
        (u + 0x1C60) as u16
    } else if u == 0x10CDu16 {
        (u + 0x1C60) as u16
    } else if 0x13A0u16 <= u && u <= 0x13EFu16 {
        (u + 0x97D0) as u16
    } else if 0x13F0u16 <= u && u <= 0x13F5u16 {
        (u + 0x0008) as u16
    } else {
        u
    }
}

fn lower_chunk_2_exec(u: u16) -> (r: u16)
    ensures r == lower_chunk_2(u),
{
    proof { reveal(lower_chunk_2); }
    if 0x0246u16 <= u && u <= 0x024Eu16 && u % 2 == 0 {
        (u + 0x0001u16)
    } else if 0x0370u16 <= u && u <= 0x0372u16 && u % 2 == 0 {
        (u + 0x0001u16)
    } else if u == 0x0376u16 {
        (u + 0x0001u16)
    } else if u == 0x037Fu16 {
        (u + 0x0074u16)
    } else if u == 0x0386u16 {
        (u + 0x0026u16)
    } else if 0x0388u16 <= u && u <= 0x038Au16 {
        (u + 0x0025u16)
    } else if u == 0x038Cu16 {
        (u + 0x0040u16)
    } else if 0x038Eu16 <= u && u <= 0x038Fu16 {
        (u + 0x003Fu16)
    } else if 0x0391u16 <= u && u <= 0x03A1u16 {
        (u + 0x0020u16)
    } else if 0x03A3u16 <= u && u <= 0x03ABu16 {
        (u + 0x0020u16)
    } else if u == 0x03CFu16 {
        (u + 0x0008u16)
    } else if 0x03D8u16 <= u && u <= 0x03EEu16 && u % 2 == 0 {
        (u + 0x0001u16)
    } else if u == 0x03F4u16 {
        (u - 0x003Cu16)
    } else if u == 0x03F7u16 {
        (u + 0x0001u16)
    } else if u == 0x03F9u16 {
        (u - 0x0007u16)
    } else if u == 0x03FAu16 {
        (u + 0x0001u16)
    } else if 0x03FDu16 <= u && u <= 0x03FFu16 {
        (u - 0x0082u16)
    } else if 0x0400u16 <= u && u <= 0x040Fu16 {
        (u + 0x0050u16)
    } else if 0x0410u16 <= u && u <= 0x042Fu16 {
        (u + 0x0020u16)
    } else if 0x0460u16 <= u && u <= 0x0480u16 && u % 2 == 0 {
        (u + 0x0001u16)
    } else if 0x048Au16 <= u && u <= 0x04BEu16 && u % 2 == 0 {
        (u + 0x0001u16)
    } else if u == 0x04C0u16 {
        (u + 0x000Fu16)
    } else if 0x04C1u16 <= u && u <= 0x04CDu16 && u % 2 == 1 {
        (u + 0x0001u16)
    } else if 0x04D0u16 <= u && u <= 0x052Eu16 && u % 2 == 0 {
        (u + 0x0001u16)
    } else if 0x0531u16 <= u && u <= 0x0556u16 {
        (u + 0x0030u16)
    } else if 0x10A0u16 <= u && u <= 0x10C5u16 {
        (u + 0x1C60u16)
    } else if u == 0x10C7u16 {
        (u + 0x1C60u16)
    } else if u == 0x10CDu16 {
        (u + 0x1C60u16)
    } else if 0x13A0u16 <= u && u <= 0x13EFu16 {
        (u + 0x97D0u16)
    } else if 0x13F0u16 <= u && u <= 0x13F5u16 {
        (u + 0x0008u16)
    } else {
        u
    }
}

#[verifier::opaque]
pub open spec fn lower_chunk_3(u: u16) -> u16 {
    if 0x1C90u16 <= u && u <= 0x1CBAu16 {
        (u - 0x0BC0) as u16
    } else if 0x1CBDu16 <= u && u <= 0x1CBFu16 {
        (u - 0x0BC0) as u16
    } else if 0x1E00u16 <= u && u <= 0x1E94u16 && u % 2 == 0 {
        (u + 0x0001) as u16
    } else if u == 0x1E9Eu16 {
        (u - 0x1DBF) as u16
    } else if 0x1EA0u16 <= u && u <= 0x1EFEu16 && u % 2 == 0 {
        (u + 0x0001) as u16
    } else if 0x1F08u16 <= u && u <= 0x1F0Fu16 {
        (u - 0x0008) as u16
    } else if 0x1F18u16 <= u && u <= 0x1F1Du16 {
        (u - 0x0008) as u16
    } else if 0x1F28u16 <= u && u <= 0x1F2Fu16 {
        (u - 0x0008) as u16
    } else if 0x1F38u16 <= u && u <= 0x1F3Fu16 {
        (u - 0x0008) as u16
    } else if 0x1F48u16 <= u && u <= 0x1F4Du16 {
        (u - 0x0008) as u16
    } else if 0x1F59u16 <= u && u <= 0x1F5Fu16 && u % 2 == 1 {
        (u - 0x0008) as u16
    } else if 0x1F68u16 <= u && u <= 0x1F6Fu16 {
        (u - 0x0008) as u16
    } else if 0x1F88u16 <= u && u <= 0x1F8Fu16 {
        (u - 0x0008) as u16
    } else if 0x1F98u16 <= u && u <= 0x1F9Fu16 {
        (u - 0x0008) as u16
    } else if 0x1FA8u16 <= u && u <= 0x1FAFu16 {
        (u - 0x0008) as u16
    } else if 0x1FB8u16 <= u && u <= 0x1FB9u16 {
        (u - 0x0008) as u16
    } else if 0x1FBAu16 <= u && u <= 0x1FBBu16 {
        (u - 0x004A) as u16
    } else if u == 0x1FBCu16 {
        (u - 0x0009) as u16
    } else if 0x1FC8u16 <= u && u <= 0x1FCBu16 {
        (u - 0x0056) as u16
    } else if u == 0x1FCCu16 {
        (u - 0x0009) as u16
    } else if 0x1FD8u16 <= u && u <= 0x1FD9u16 {
        (u - 0x0008) as u16
    } else if 0x1FDAu16 <= u && u <= 0x1FDBu16 {
        (u - 0x0064) as u16
    } else if 0x1FE8u16 <= u && u <= 0x1FE9u16 {
        (u - 0x0008) as u16
    } else if 0x1FEAu16 <= u && u <= 0x1FEBu16 {
        (u - 0x0070) as u16
    } else if u == 0x1FECu16 {
        (u - 0x0007) as u16
    } else if 0x1FF8u16 <= u && u <= 0x1FF9u16 {
        (u - 0x0080) as u16
    } else if 0x1FFAu16 <= u && u <= 0x1FFBu16 {
        (u - 0x007E) as u16
    } else if u == 0x1FFCu16 {
        (u - 0x0009) as u16
    } else if u == 0x2126u16 {
        (u - 0x1D5D) as u16
    } else if u == 0x212Au16 {
        (u - 0x20BF) as u16
    } else {
        u
    }
}

fn lower_chunk_3_exec(u: u16) -> (r: u16)
    ensures r == lower_chunk_3(u),
{
    proof { reveal(lower_chunk_3); }
    if 0x1C90u16 <= u && u <= 0x1CBAu16 {
        (u - 0x0BC0u16)
    } else if 0x1CBDu16 <= u && u <= 0x1CBFu16 {
        (u - 0x0BC0u16)
    } else if 0x1E00u16 <= u && u <= 0x1E94u16 && u % 2 == 0 {
        (u + 0x0001u16)
    } else if u == 0x1E9Eu16 {
        (u - 0x1DBFu16)
    } else if 0x1EA0u16 <= u && u <= 0x1EFEu16 && u % 2 == 0 {
        (u + 0x0001u16)
    } else if 0x1F08u16 <= u && u <= 0x1F0Fu16 {
        (u - 0x0008u16)
    } else if 0x1F18u16 <= u && u <= 0x1F1Du16 {
        (u - 0x0008u16)
    } else if 0x1F28u16 <= u && u <= 0x1F2Fu16 {
        (u - 0x0008u16)
    } else if 0x1F38u16 <= u && u <= 0x1F3Fu16 {
        (u - 0x0008u16)
    } else if 0x1F48u16 <= u && u <= 0x1F4Du16 {
        (u - 0x0008u16)
    } else if 0x1F59u16 <= u && u <= 0x1F5Fu16 && u % 2 == 1 {
        (u - 0x0008u16)
    } else if 0x1F68u16 <= u && u <= 0x1F6Fu16 {
        (u - 0x0008u16)
    } else if 0x1F88u16 <= u && u <= 0x1F8Fu16 {
        (u - 0x0008u16)
    } else if 0x1F98u16 <= u && u <= 0x1F9Fu16 {
        (u - 0x0008u16)
    } else if 0x1FA8u16 <= u && u <= 0x1FAFu16 {
        (u - 0x0008u16)
    } else if 0x1FB8u16 <= u && u <= 0x1FB9u16 {
        (u - 0x0008u16)
    } else if 0x1FBAu16 <= u && u <= 0x1FBBu16 {
        (u - 0x004Au16)
    } else if u == 0x1FBCu16 {
        (u - 0x0009u16)
    } else if 0x1FC8u16 <= u && u <= 0x1FCBu16 {
        (u - 0x0056u16)
    } else if u == 0x1FCCu16 {
        (u - 0x0009u16)
    } else if 0x1FD8u16 <= u && u <= 0x1FD9u16 {
        (u - 0x0008u16)
    } else if 0x1FDAu16 <= u && u <= 0x1FDBu16 {
        (u - 0x0064u16)
    } else if 0x1FE8u16 <= u && u <= 0x1FE9u16 {
        (u - 0x0008u16)
    } else if 0x1FEAu16 <= u && u <= 0x1FEBu16 {
        (u - 0x0070u16)
    } else if u == 0x1FECu16 {
        (u - 0x0007u16)
    } else if 0x1FF8u16 <= u && u <= 0x1FF9u16 {
        (u - 0x0080u16)
    } else if 0x1FFAu16 <= u && u <= 0x1FFBu16 {
        (u - 0x007Eu16)
    } else if u == 0x1FFCu16 {
        (u - 0x0009u16)
    } else if u == 0x2126u16 {
        (u - 0x1D5Du16)
    } else if u == 0x212Au16 {
        (u - 0x20BFu16)
    } else {
        u
    }
}

#[verifier::opaque]
pub open spec fn lower_chunk_4(u: u16) -> u16 {
    if u == 0x212Bu16 {
        (u - 0x2046) as u16
    } else if u == 0x2132u16 {
        (u + 0x001C) as u16
    } else if 0x2160u16 <= u && u <= 0x216Fu16 {
        (u + 0x0010) as u16
    } else if u == 0x2183u16 {
        (u + 0x0001) as u16
    } else if 0x24B6u16 <= u && u <= 0x24CFu16 {
        (u + 0x001A) as u16
    } else if 0x2C00u16 <= u && u <= 0x2C2Fu16 {
        (u + 0x0030) as u16
    } else if u == 0x2C60u16 {
        (u + 0x0001) as u16
    } else if u == 0x2C62u16 {
        (u - 0x29F7) as u16
    } else if u == 0x2C63u16 {
        (u - 0x0EE6) as u16
    } else if u == 0x2C64u16 {
        (u - 0x29E7) as u16
    } else if 0x2C67u16 <= u && u <= 0x2C6Bu16 && u % 2 == 1 {
        (u + 0x0001) as u16
    } else if u == 0x2C6Du16 {
        (u - 0x2A1C) as u16
    } else if u == 0x2C6Eu16 {
        (u - 0x29FD) as u16
    } else if u == 0x2C6Fu16 {
        (u - 0x2A1F) as u16
    } else if u == 0x2C70u16 {
        (u - 0x2A1E) as u16
    } else if u == 0x2C72u16 {
        (u + 0x0001) as u16
    } else if u == 0x2C75u16 {
        (u + 0x0001) as u16
    } else if 0x2C7Eu16 <= u && u <= 0x2C7Fu16 {
        (u - 0x2A3F) as u16
    } else if 0x2C80u16 <= u && u <= 0x2CE2u16 && u % 2 == 0 {
        (u + 0x0001) as u16
    } else if 0x2CEBu16 <= u && u <= 0x2CEDu16 && u % 2 == 1 {
        (u + 0x0001) as u16
    } else if u == 0x2CF2u16 {
        (u + 0x0001) as u16
    } else if 0xA640u16 <= u && u <= 0xA66Cu16 && u % 2 == 0 {
        (u + 0x0001) as u16
    } else if 0xA680u16 <= u && u <= 0xA69Au16 && u % 2 == 0 {
        (u + 0x0001) as u16
    } else if 0xA722u16 <= u && u <= 0xA72Eu16 && u % 2 == 0 {
        (u + 0x0001) as u16
    } else if 0xA732u16 <= u && u <= 0xA76Eu16 && u % 2 == 0 {
        (u + 0x0001) as u16
    } else if 0xA779u16 <= u && u <= 0xA77Bu16 && u % 2 == 1 {
        (u + 0x0001) as u16
    } else if u == 0xA77Du16 {
        (u - 0x8A04) as u16
    } else if 0xA77Eu16 <= u && u <= 0xA786u16 && u % 2 == 0 {
        (u + 0x0001) as u16
    } else if u == 0xA78Bu16 {
        (u + 0x0001) as u16
    } else if u == 0xA78Du16 {
        (u - 0xA528) as u16
    } else {
        u
    }
}

fn lower_chunk_4_exec(u: u16) -> (r: u16)
    ensures r == lower_chunk_4(u),
{
    proof { reveal(lower_chunk_4); }
    if u == 0x212Bu16 {
        (u - 0x2046u16)
    } else if u == 0x2132u16 {
        (u + 0x001Cu16)
    } else if 0x2160u16 <= u && u <= 0x216Fu16 {
        (u + 0x0010u16)
    } else if u == 0x2183u16 {
        (u + 0x0001u16)
    } else if 0x24B6u16 <= u && u <= 0x24CFu16 {
        (u + 0x001Au16)
    } else if 0x2C00u16 <= u && u <= 0x2C2Fu16 {
        (u + 0x0030u16)
    } else if u == 0x2C60u16 {
        (u + 0x0001u16)
    } else if u == 0x2C62u16 {
        (u - 0x29F7u16)
    } else if u == 0x2C63u16 {
        (u - 0x0EE6u16)
    } else if u == 0x2C64u16 {
        (u - 0x29E7u16)
    } else if 0x2C67u16 <= u && u <= 0x2C6Bu16 && u % 2 == 1 {
        (u + 0x0001u16)
    } else if u == 0x2C6Du16 {
        (u - 0x2A1Cu16)
    } else if u == 0x2C6Eu16 {
        (u - 0x29FDu16)
    } else if u == 0x2C6Fu16 {
        (u - 0x2A1Fu16)
    } else if u == 0x2C70u16 {
        (u - 0x2A1Eu16)
    } else if u == 0x2C72u16 {
        (u + 0x0001u16)
    } else if u == 0x2C75u16 {
        (u + 0x0001u16)
    } else if 0x2C7Eu16 <= u && u <= 0x2C7Fu16 {
        (u - 0x2A3Fu16)
    } else if 0x2C80u16 <= u && u <= 0x2CE2u16 && u % 2 == 0 {
        (u + 0x0001u16)
    } else if 0x2CEBu16 <= u && u <= 0x2CEDu16 && u % 2 == 1 {
        (u + 0x0001u16)
    } else if u == 0x2CF2u16 {
        (u + 0x0001u16)
    } else if 0xA640u16 <= u && u <= 0xA66Cu16 && u % 2 == 0 {
        (u + 0x0001u16)
    } else if 0xA680u16 <= u && u <= 0xA69Au16 && u % 2 == 0 {
        (u + 0x0001u16)
    } else if 0xA722u16 <= u && u <= 0xA72Eu16 && u % 2 == 0 {
        (u + 0x0001u16)
    } else if 0xA732u16 <= u && u <= 0xA76Eu16 && u % 2 == 0 {
        (u + 0x0001u16)
    } else if 0xA779u16 <= u && u <= 0xA77Bu16 && u % 2 == 1 {
        (u + 0x0001u16)
    } else if u == 0xA77Du16 {
        (u - 0x8A04u16)
    } else if 0xA77Eu16 <= u && u <= 0xA786u16 && u % 2 == 0 {
        (u + 0x0001u16)
    } else if u == 0xA78Bu16 {
        (u + 0x0001u16)
    } else if u == 0xA78Du16 {
        (u - 0xA528u16)
    } else {
        u
    }
}

#[verifier::opaque]
pub open spec fn lower_chunk_5(u: u16) -> u16 {
    if 0xA790u16 <= u && u <= 0xA792u16 && u % 2 == 0 {
        (u + 0x0001) as u16
    } else if 0xA796u16 <= u && u <= 0xA7A8u16 && u % 2 == 0 {
        (u + 0x0001) as u16
    } else if u == 0xA7AAu16 {
        (u - 0xA544) as u16
    } else if u == 0xA7ABu16 {
        (u - 0xA54F) as u16
    } else if u == 0xA7ACu16 {
        (u - 0xA54B) as u16
    } else if u == 0xA7ADu16 {
        (u - 0xA541) as u16
    } else if u == 0xA7AEu16 {
        (u - 0xA544) as u16
    } else if u == 0xA7B0u16 {
        (u - 0xA512) as u16
    } else if u == 0xA7B1u16 {
        (u - 0xA52A) as u16
    } else if u == 0xA7B2u16 {
        (u - 0xA515) as u16
    } else if u == 0xA7B3u16 {
        (u + 0x03A0) as u16
    } else if 0xA7B4u16 <= u && u <= 0xA7C2u16 && u % 2 == 0 {
        (u + 0x0001) as u16
    } else if u == 0xA7C4u16 {
        (u - 0x0030) as u16
    } else if u == 0xA7C5u16 {
        (u - 0xA543) as u16
    } else if u == 0xA7C6u16 {
        (u - 0x8A38) as u16
    } else if 0xA7C7u16 <= u && u <= 0xA7C9u16 && u % 2 == 1 {
        (u + 0x0001) as u16
    } else if u == 0xA7D0u16 {
        (u + 0x0001) as u16
    } else if 0xA7D6u16 <= u && u <= 0xA7D8u16 && u % 2 == 0 {
        (u + 0x0001) as u16
    } else if u == 0xA7F5u16 {
        (u + 0x0001) as u16
    } else if 0xFF21u16 <= u && u <= 0xFF3Au16 {
        (u + 0x0020) as u16
    } else {
        u
    }
}

fn lower_chunk_5_exec(u: u16) -> (r: u16)
    ensures r == lower_chunk_5(u),
{
    proof { reveal(lower_chunk_5); }
    if 0xA790u16 <= u && u <= 0xA792u16 && u % 2 == 0 {
        (u + 0x0001u16)
    } else if 0xA796u16 <= u && u <= 0xA7A8u16 && u % 2 == 0 {
        (u + 0x0001u16)
    } else if u == 0xA7AAu16 {
        (u - 0xA544u16)
    } else if u == 0xA7ABu16 {
        (u - 0xA54Fu16)
    } else if u == 0xA7ACu16 {
        (u - 0xA54Bu16)
    } else if u == 0xA7ADu16 {
        (u - 0xA541u16)
    } else if u == 0xA7AEu16 {
        (u - 0xA544u16)
    } else if u == 0xA7B0u16 {
        (u - 0xA512u16)
    } else if u == 0xA7B1u16 {
        (u - 0xA52Au16)
    } else if u == 0xA7B2u16 {
        (u - 0xA515u16)
    } else if u == 0xA7B3u16 {
        (u + 0x03A0u16)
    } else if 0xA7B4u16 <= u && u <= 0xA7C2u16 && u % 2 == 0 {
        (u + 0x0001u16)
    } else if u == 0xA7C4u16 {
        (u - 0x0030u16)
    } else if u == 0xA7C5u16 {
        (u - 0xA543u16)
    } else if u == 0xA7C6u16 {
        (u - 0x8A38u16)
    } else if 0xA7C7u16 <= u && u <= 0xA7C9u16 && u % 2 == 1 {
        (u + 0x0001u16)
    } else if u == 0xA7D0u16 {
        (u + 0x0001u16)
    } else if 0xA7D6u16 <= u && u <= 0xA7D8u16 && u % 2 == 0 {
        (u + 0x0001u16)
    } else if u == 0xA7F5u16 {
        (u + 0x0001u16)
    } else if 0xFF21u16 <= u && u <= 0xFF3Au16 {
        (u + 0x0020u16)
    } else {
        u
    }
}

#[verifier::opaque]
pub open spec fn lower_u16(u: u16) -> u16 {
    if u < 0x0080u16 {
        if 0x0041u16 <= u && u <= 0x005Au16 {
            (u + 0x0020) as u16
        } else {
            u
        }
    } else if u == 0x0130u16 || (0xD800u16 <= u && u <= 0xDFFFu16) {
        u
    } else if u <= 0x01A9u16 {
        lower_chunk_0(u)
    } else if u <= 0x0245u16 {
        lower_chunk_1(u)
    } else if u <= 0x13F5u16 {
        lower_chunk_2(u)
    } else if u <= 0x212Au16 {
        lower_chunk_3(u)
    } else if u <= 0xA78Du16 {
        lower_chunk_4(u)
    } else {
        lower_chunk_5(u)
    }
}

pub fn lower_u16_exec(u: u16) -> (r: u16)
    ensures r == lower_u16(u),
{
    proof { reveal(lower_u16); }
    if u < 0x0080u16 {
        if 0x0041u16 <= u && u <= 0x005Au16 {
            u + 0x0020u16
        } else {
            u
        }
    } else if u == 0x0130u16 || (0xD800u16 <= u && u <= 0xDFFFu16) {
        u
    } else if u <= 0x01A9u16 {
        lower_chunk_0_exec(u)
    } else if u <= 0x0245u16 {
        lower_chunk_1_exec(u)
    } else if u <= 0x13F5u16 {
        lower_chunk_2_exec(u)
    } else if u <= 0x212Au16 {
        lower_chunk_3_exec(u)
    } else if u <= 0xA78Du16 {
        lower_chunk_4_exec(u)
    } else {
        lower_chunk_5_exec(u)
    }
}

} // verus!
