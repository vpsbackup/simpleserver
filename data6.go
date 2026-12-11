package main

var IPMap6 map[string]IPGeoInfo

// IPMap6 contains one IPv6 endpoint for every province/carrier pair. The
// addresses and labels were checked against ipv6.dat on 2026-12-11.
func init() {
	IPMap6 = make(map[string]IPGeoInfo)
	IPMap6["[2408:8000:c000::80]:80"] = IPGeoInfo{
		ISP:      "联通",
		Region:   "安徽",
		Version:  "6",
		District: "华东",
	}
	IPMap6["[2409:8087:8007::80]:80"] = IPGeoInfo{
		ISP:      "移动",
		Region:   "安徽",
		Version:  "6",
		District: "华东",
	}
	IPMap6["[240e:108:87::80]:80"] = IPGeoInfo{
		ISP:      "电信",
		Region:   "安徽",
		Version:  "6",
		District: "华东",
	}
	IPMap6["[2409:8c28:6c07:26:3a::c]:80"] = IPGeoInfo{
		ISP:      "移动",
		Region:   "浙江",
		Version:  "6",
		District: "华东",
	}
	IPMap6["[2408:8000:b000::80]:80"] = IPGeoInfo{
		ISP:      "联通",
		Region:   "浙江",
		Version:  "6",
		District: "华东",
	}
	IPMap6["[240e:f7:e000:605:6c::b5]:80"] = IPGeoInfo{
		ISP:      "电信",
		Region:   "浙江",
		Version:  "6",
		District: "华东",
	}
	IPMap6["[240e:935:a00:10e:40::10]:80"] = IPGeoInfo{
		ISP:      "电信",
		Region:   "甘肃",
		Version:  "6",
		District: "西北",
	}
	IPMap6["[2408:8001:c000::80]:80"] = IPGeoInfo{
		ISP:      "联通",
		Region:   "甘肃",
		Version:  "6",
		District: "西北",
	}
	IPMap6["[2409:8c74:f100:e04:60::15]:80"] = IPGeoInfo{
		ISP:      "移动",
		Region:   "甘肃",
		Version:  "6",
		District: "西北",
	}
	IPMap6["[2409:8c7a:c200:210:5e::d]:80"] = IPGeoInfo{
		ISP:      "移动",
		Region:   "宁夏",
		Version:  "6",
		District: "西北",
	}
	IPMap6["[2408:8278:1400::80]:80"] = IPGeoInfo{
		ISP:      "联通",
		Region:   "宁夏",
		Version:  "6",
		District: "西北",
	}
	IPMap6["[240e:108:9b::80]:80"] = IPGeoInfo{
		ISP:      "电信",
		Region:   "宁夏",
		Version:  "6",
		District: "西北",
	}
	IPMap6["[240e:bf:c800:2915::59]:80"] = IPGeoInfo{
		ISP:      "电信",
		Region:   "陕西",
		Version:  "6",
		District: "西北",
	}
	IPMap6["[2408:8670:9cf0:0:45::10]:80"] = IPGeoInfo{
		ISP:      "联通",
		Region:   "陕西",
		Version:  "6",
		District: "西北",
	}
	IPMap6["[2409:8087:8008::80]:80"] = IPGeoInfo{
		ISP:      "移动",
		Region:   "陕西",
		Version:  "6",
		District: "西北",
	}
	IPMap6["[240e:108:98::80]:80"] = IPGeoInfo{
		ISP:      "电信",
		Region:   "黑龙江",
		Version:  "6",
		District: "东北",
	}
	IPMap6["[2409:8c1c:300:1b:5e::30]:80"] = IPGeoInfo{
		ISP:      "移动",
		Region:   "黑龙江",
		Version:  "6",
		District: "东北",
	}
	IPMap6["[2408:8000::80]:80"] = IPGeoInfo{
		ISP:      "联通",
		Region:   "黑龙江",
		Version:  "6",
		District: "东北",
	}
	IPMap6["[2408:822a::80]:80"] = IPGeoInfo{
		ISP:      "联通",
		Region:   "内蒙古",
		Version:  "6",
		District: "华北",
	}
	IPMap6["[2409:8d80:5100::80]:80"] = IPGeoInfo{
		ISP:      "移动",
		Region:   "内蒙古",
		Version:  "6",
		District: "华北",
	}
	IPMap6["[240e:318::80]:80"] = IPGeoInfo{
		ISP:      "电信",
		Region:   "内蒙古",
		Version:  "6",
		District: "华北",
	}
	IPMap6["[2409:8c6a:b021:50::62]:80"] = IPGeoInfo{
		ISP:      "移动",
		Region:   "贵州",
		Version:  "6",
		District: "西南",
	}
	IPMap6["[2408:876a:1000:e2:4c::]:80"] = IPGeoInfo{
		ISP:      "联通",
		Region:   "贵州",
		Version:  "6",
		District: "西南",
	}
	IPMap6["[240e:938:a05:32:3d::]:80"] = IPGeoInfo{
		ISP:      "电信",
		Region:   "贵州",
		Version:  "6",
		District: "西南",
	}
	IPMap6["[2408:8001:9000::80]:80"] = IPGeoInfo{
		ISP:      "联通",
		Region:   "云南",
		Version:  "6",
		District: "西南",
	}
	IPMap6["[2409:896d:fffd::80]:80"] = IPGeoInfo{
		ISP:      "移动",
		Region:   "云南",
		Version:  "6",
		District: "西南",
	}
	IPMap6["[240e:94c:0:115:60::3]:80"] = IPGeoInfo{
		ISP:      "电信",
		Region:   "云南",
		Version:  "6",
		District: "西南",
	}
	IPMap6["[2408:8001:f000::80]:80"] = IPGeoInfo{
		ISP:      "联通",
		Region:   "新疆",
		Version:  "6",
		District: "西北",
	}
	IPMap6["[240e:108:8b::80]:80"] = IPGeoInfo{
		ISP:      "电信",
		Region:   "新疆",
		Version:  "6",
		District: "西北",
	}
	IPMap6["[2409:877c:7ef0::80]:80"] = IPGeoInfo{
		ISP:      "移动",
		Region:   "新疆",
		Version:  "6",
		District: "西北",
	}
	IPMap6["[240e:108:91::80]:80"] = IPGeoInfo{
		ISP:      "电信",
		Region:   "青海",
		Version:  "6",
		District: "西北",
	}
	IPMap6["[2409:8c78:100:21:3a::16]:80"] = IPGeoInfo{
		ISP:      "移动",
		Region:   "青海",
		Version:  "6",
		District: "西北",
	}
	IPMap6["[2408:8776:1:69:70::4]:80"] = IPGeoInfo{
		ISP:      "联通",
		Region:   "青海",
		Version:  "6",
		District: "西北",
	}
	IPMap6["[240e:97d:4:1e02:13::]:80"] = IPGeoInfo{
		ISP:      "电信",
		Region:   "广东",
		Version:  "6",
		District: "华南",
	}
	IPMap6["[2408:8456:0:200::80]:80"] = IPGeoInfo{
		ISP:      "联通",
		Region:   "广东",
		Version:  "6",
		District: "华南",
	}
	IPMap6["[2409:8d80:5107:bb99::80]:80"] = IPGeoInfo{
		ISP:      "移动",
		Region:   "广东",
		Version:  "6",
		District: "华南",
	}
	IPMap6["[2408:8001:7000::80]:80"] = IPGeoInfo{
		ISP:      "联通",
		Region:   "四川",
		Version:  "6",
		District: "西南",
	}
	IPMap6["[2409:8087:8004::80]:80"] = IPGeoInfo{
		ISP:      "移动",
		Region:   "四川",
		Version:  "6",
		District: "西南",
	}
	IPMap6["[240e:974:c900:1:70::10]:80"] = IPGeoInfo{
		ISP:      "电信",
		Region:   "四川",
		Version:  "6",
		District: "西南",
	}
	IPMap6["[2409:8050::80]:80"] = IPGeoInfo{
		ISP:      "移动",
		Region:   "湖南",
		Version:  "6",
		District: "华中",
	}
	IPMap6["[240e:c2:1800:31::1af]:80"] = IPGeoInfo{
		ISP:      "电信",
		Region:   "湖南",
		Version:  "6",
		District: "华中",
	}
	IPMap6["[2408:8001:2000::80]:80"] = IPGeoInfo{
		ISP:      "联通",
		Region:   "湖南",
		Version:  "6",
		District: "华中",
	}
	IPMap6["[2408:8726:1001:151:62::45]:80"] = IPGeoInfo{
		ISP:      "联通",
		Region:   "山西",
		Version:  "6",
		District: "华北",
	}
	IPMap6["[240e:108:8e::80]:80"] = IPGeoInfo{
		ISP:      "电信",
		Region:   "山西",
		Version:  "6",
		District: "华北",
	}
	IPMap6["[2409:8c0c:310:21a::99]:80"] = IPGeoInfo{
		ISP:      "移动",
		Region:   "山西",
		Version:  "6",
		District: "华北",
	}
	IPMap6["[240e:108:2e::80]:80"] = IPGeoInfo{
		ISP:      "电信",
		Region:   "西藏",
		Version:  "6",
		District: "西南",
	}
	IPMap6["[2409:817f:500::80]:80"] = IPGeoInfo{
		ISP:      "移动",
		Region:   "西藏",
		Version:  "6",
		District: "西南",
	}
	IPMap6["[2408:826e::80]:80"] = IPGeoInfo{
		ISP:      "联通",
		Region:   "西藏",
		Version:  "6",
		District: "西南",
	}
	IPMap6["[240e:96c:6400:702:30::1e]:80"] = IPGeoInfo{
		ISP:      "电信",
		Region:   "上海",
		Version:  "6",
		District: "华东",
	}
	IPMap6["[2408:8026:400::80]:80"] = IPGeoInfo{
		ISP:      "联通",
		Region:   "上海",
		Version:  "6",
		District: "华东",
	}
	IPMap6["[2409:8087:8002::80]:80"] = IPGeoInfo{
		ISP:      "移动",
		Region:   "上海",
		Version:  "6",
		District: "华东",
	}
	IPMap6["[2408:874f:b000:4:253::71]:80"] = IPGeoInfo{
		ISP:      "联通",
		Region:   "湖北",
		Version:  "6",
		District: "华中",
	}
	IPMap6["[240e:108:2b::80]:80"] = IPGeoInfo{
		ISP:      "电信",
		Region:   "湖北",
		Version:  "6",
		District: "华中",
	}
	IPMap6["[2409:8d80:6000::80]:80"] = IPGeoInfo{
		ISP:      "移动",
		Region:   "湖北",
		Version:  "6",
		District: "华中",
	}
	IPMap6["[2409:8c44:2:10a:68::2b]:80"] = IPGeoInfo{
		ISP:      "移动",
		Region:   "河南",
		Version:  "6",
		District: "华中",
	}
	IPMap6["[240e:108:4d::80]:80"] = IPGeoInfo{
		ISP:      "电信",
		Region:   "河南",
		Version:  "6",
		District: "华中",
	}
	IPMap6["[2408:8722:3801:10:6c::26]:80"] = IPGeoInfo{
		ISP:      "联通",
		Region:   "河南",
		Version:  "6",
		District: "华中",
	}
	IPMap6["[2409:8087:8003::80]:80"] = IPGeoInfo{
		ISP:      "移动",
		Region:   "北京",
		Version:  "6",
		District: "华北",
	}
	IPMap6["[2408:832a::80]:80"] = IPGeoInfo{
		ISP:      "联通",
		Region:   "北京",
		Version:  "6",
		District: "华北",
	}
	IPMap6["[240e:0:a::80]:80"] = IPGeoInfo{
		ISP:      "电信",
		Region:   "北京",
		Version:  "6",
		District: "华北",
	}
	IPMap6["[240e:90c:a201:0:67::9a]:80"] = IPGeoInfo{
		ISP:      "电信",
		Region:   "辽宁",
		Version:  "6",
		District: "东北",
	}
	IPMap6["[2409:8d80:4011:ec7e::80]:80"] = IPGeoInfo{
		ISP:      "移动",
		Region:   "辽宁",
		Version:  "6",
		District: "东北",
	}
	IPMap6["[2408:872f:20:210::13b]:80"] = IPGeoInfo{
		ISP:      "联通",
		Region:   "辽宁",
		Version:  "6",
		District: "东北",
	}
	IPMap6["[2408:8719:2000:1c0:6c::3d]:80"] = IPGeoInfo{
		ISP:      "联通",
		Region:   "山东",
		Version:  "6",
		District: "华东",
	}
	IPMap6["[240e:946:6004:3:32::1a]:80"] = IPGeoInfo{
		ISP:      "电信",
		Region:   "山东",
		Version:  "6",
		District: "华东",
	}
	IPMap6["[2409:8c3c:8100:10:5e::8]:80"] = IPGeoInfo{
		ISP:      "移动",
		Region:   "山东",
		Version:  "6",
		District: "华东",
	}
	IPMap6["[2409:8d80:5122:b474::80]:80"] = IPGeoInfo{
		ISP:      "移动",
		Region:   "江西",
		Version:  "6",
		District: "华东",
	}
	IPMap6["[240e:cd:ff00:113:70::16]:80"] = IPGeoInfo{
		ISP:      "电信",
		Region:   "江西",
		Version:  "6",
		District: "华东",
	}
	IPMap6["[2408:874d:a00:b::53]:80"] = IPGeoInfo{
		ISP:      "联通",
		Region:   "江西",
		Version:  "6",
		District: "华东",
	}
	IPMap6["[240e:878:16:c000::80]:80"] = IPGeoInfo{
		ISP:      "电信",
		Region:   "江苏",
		Version:  "6",
		District: "华东",
	}
	IPMap6["[2409:8d80:4111:89fe::80]:80"] = IPGeoInfo{
		ISP:      "移动",
		Region:   "江苏",
		Version:  "6",
		District: "华东",
	}
	IPMap6["[2408:873c:3011:10::5d]:80"] = IPGeoInfo{
		ISP:      "联通",
		Region:   "江苏",
		Version:  "6",
		District: "华东",
	}
	IPMap6["[2409:8034::80]:80"] = IPGeoInfo{
		ISP:      "移动",
		Region:   "福建",
		Version:  "6",
		District: "华东",
	}
	IPMap6["[2408:8749:c110:701:3c::1a]:80"] = IPGeoInfo{
		ISP:      "联通",
		Region:   "福建",
		Version:  "6",
		District: "华东",
	}
	IPMap6["[240e:108:27::80]:80"] = IPGeoInfo{
		ISP:      "电信",
		Region:   "福建",
		Version:  "6",
		District: "华东",
	}
	IPMap6["[240e:950:1:2002:67::]:80"] = IPGeoInfo{
		ISP:      "电信",
		Region:   "广西",
		Version:  "6",
		District: "华南",
	}
	IPMap6["[2408:8001:4000::80]:80"] = IPGeoInfo{
		ISP:      "联通",
		Region:   "广西",
		Version:  "6",
		District: "华南",
	}
	IPMap6["[2409:8d80:6122:2d6a::80]:80"] = IPGeoInfo{
		ISP:      "移动",
		Region:   "广西",
		Version:  "6",
		District: "华南",
	}
	IPMap6["[2408:8362:600::80]:80"] = IPGeoInfo{
		ISP:      "联通",
		Region:   "重庆",
		Version:  "6",
		District: "西南",
	}
	IPMap6["[240e:108:90::80]:80"] = IPGeoInfo{
		ISP:      "电信",
		Region:   "重庆",
		Version:  "6",
		District: "西南",
	}
	IPMap6["[2409:8760:1e81:51:40::18]:80"] = IPGeoInfo{
		ISP:      "移动",
		Region:   "重庆",
		Version:  "6",
		District: "西南",
	}
	IPMap6["[2408:8210:b00::80]:80"] = IPGeoInfo{
		ISP:      "联通",
		Region:   "天津",
		Version:  "6",
		District: "华北",
	}
	IPMap6["[2409:8c02:218:102:42::8]:80"] = IPGeoInfo{
		ISP:      "移动",
		Region:   "天津",
		Version:  "6",
		District: "华北",
	}
	IPMap6["[240e:928:501:23:39::13]:80"] = IPGeoInfo{
		ISP:      "电信",
		Region:   "天津",
		Version:  "6",
		District: "华北",
	}
	IPMap6["[2408:871a:5500:c:20::3]:80"] = IPGeoInfo{
		ISP:      "联通",
		Region:   "河北",
		Version:  "6",
		District: "华北",
	}
	IPMap6["[2409:8d80:4228:416b::80]:80"] = IPGeoInfo{
		ISP:      "移动",
		Region:   "河北",
		Version:  "6",
		District: "华北",
	}
	IPMap6["[240e:108:2d::80]:80"] = IPGeoInfo{
		ISP:      "电信",
		Region:   "河北",
		Version:  "6",
		District: "华北",
	}
	IPMap6["[2409:8c5e:5000:210:79::d]:80"] = IPGeoInfo{
		ISP:      "移动",
		Region:   "海南",
		Version:  "6",
		District: "华南",
	}
	IPMap6["[2408:8760:112:100::52]:80"] = IPGeoInfo{
		ISP:      "联通",
		Region:   "海南",
		Version:  "6",
		District: "华南",
	}
	IPMap6["[240e:914:a003:3:70::18]:80"] = IPGeoInfo{
		ISP:      "电信",
		Region:   "海南",
		Version:  "6",
		District: "华南",
	}
	IPMap6["[2409:8d80:5219:4acb::80]:80"] = IPGeoInfo{
		ISP:      "移动",
		Region:   "吉林",
		Version:  "6",
		District: "东北",
	}
	IPMap6["[240e:108:97::80]:80"] = IPGeoInfo{
		ISP:      "电信",
		Region:   "吉林",
		Version:  "6",
		District: "东北",
	}
	IPMap6["[2408:8000:7000::80]:80"] = IPGeoInfo{
		ISP:      "联通",
		Region:   "吉林",
		Version:  "6",
		District: "东北",
	}
}
