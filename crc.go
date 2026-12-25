package main

// crcCCITT computes CRC-16/CCITT-FALSE (init 0xFFFF, poly 0x1021),
// used by Logitech HID++ 2.0 0x8100 onboard profile sectors.
func crcCCITT(data []byte) uint16 {
	var crc uint16 = 0xFFFF
	for _, b := range data {
		crc ^= uint16(b) << 8
		for i := 0; i < 8; i++ {
			if crc&0x8000 != 0 {
				crc = (crc << 1) ^ 0x1021
			} else {
				crc <<= 1
			}
		}
	}
	return crc
}

func crcOK(sector []byte, size int) bool {
	if size < 2 || len(sector) < size {
		return false
	}
	stored := uint16(sector[size-2])<<8 | uint16(sector[size-1])
	return crcCCITT(sector[:size-2]) == stored
}
