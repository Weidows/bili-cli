package biliapi

// Fingerprint parameters required by space/search risk control. They describe
// a generic desktop WebGL renderer; Bilibili only checks that the fields exist
// and are well-formed.
const (
	fingerprintDMImgList = "[]"
	fingerprintDMImgStr  = "V2ViR0wgMS4wIChPcGVuR0wgRVMgMi4wIENocm9taXVtKQ"
	fingerprintDMCover   = "QU5HTEUgKEludGVsLCBJbnRlbChSKSBVSEQgR3JhcGhpY3MgNjMwICgweDAwMDAzRTlCKSBEaXJlY3QzRDExIHZzXzVfMCBwc181XzApLCBvciBzaW1pbGFy"
	fingerprintDMImgInt  = `{"ds":[],"wh":[0,0,0],"of":[0,0,0]}`
)

func fingerprintParams() map[string]string {
	return map[string]string{
		"dm_img_list":      fingerprintDMImgList,
		"dm_img_str":       fingerprintDMImgStr,
		"dm_cover_img_str": fingerprintDMCover,
		"dm_img_inter":     fingerprintDMImgInt,
	}
}

func withFingerprint(base map[string]string) map[string]string {
	out := make(map[string]string, len(base)+4)
	for k, v := range base {
		out[k] = v
	}
	for k, v := range fingerprintParams() {
		out[k] = v
	}
	return out
}
