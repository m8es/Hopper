package ios

import (
	"encoding/json"
	"fmt"
)

// Google Play in-app purchases, as Unity IAP's Java side
// (com.unity.purchasing.googleplay.GooglePlayPurchasing) gives them to the
// game. Smart Cycle games are unlocked by a purchase made on the owner's
// Google account; Google Play no longer offers these apps, so the store
// can't be asked. Hopper answers as the store does for an account that
// owns them: every non-consumable product comes back with its receipt
// (as "restore purchases" would), and a purchase succeeds.

const iapPlay = "com/unity/purchasing/googleplay/GooglePlayPurchasing"
const iapCallback = "com/unity/purchasing/common/IUnityCallback"

// iapReceipt is the receipt Hopper gives for a product: Google Play's
// purchase record, unsigned.
func iapReceipt(pkg, id, tx string) string {
	purchase, _ := json.Marshal(map[string]any{"orderId": tx, "packageName": pkg, "productId": id,
		"purchaseTime": 1500000000000, "purchaseState": 0, "purchaseToken": tx})
	r, _ := json.Marshal(map[string]any{"json": string(purchase), "signature": ""})
	return string(r)
}

func init() {
	jm := javaMethods
	var cb *jobj // the game's IUnityCallback
	instance := func(c *jcall) uint64 {
		cb = c.Obj(0)
		return c.New(&jobj{cls: iapPlay})
	}
	// (Unity's reflection names the argument's class with dots)
	jm[iapPlay+".instance(L"+iapCallback+";)L"+iapPlay+";"] = instance
	jm[iapPlay+".instance(Lcom.unity.purchasing.common.IUnityCallback;)Ljava/lang/Object;"] = instance
	for _, n := range []string{"SetFeatures(Ljava/lang/String;)V", "FinishTransaction(Ljava/lang/String;Ljava/lang/String;)V",
		"SetUnityVrEnabled(Z)V", "RestoreTransactions()V"} {
		jm[iapPlay+"."+n] = func(c *jcall) uint64 { return 0 }
	}
	reply := func(c *jcall, name, sig string, args ...string) {
		m, to := c.m, cb
		m.javaLater(func() {
			var a []uint32
			for _, s := range args {
				a = append(a, m.jni.newString(s))
			}
			m.callJava(to, iapCallback, name, sig, a...)
		})
	}
	pkg := func(c *jcall) string {
		if c.m.Android != nil {
			return c.m.Android.Package
		}
		return ""
	}
	// RetrieveProducts(definitions JSON): [{"id", "storeSpecificId", "type"}]
	jm[iapPlay+".RetrieveProducts(Ljava/lang/String;)V"] = func(c *jcall) uint64 {
		var defs []map[string]any
		json.Unmarshal([]byte(c.Str(0)), &defs)
		var out []map[string]any
		for _, d := range defs {
			id, _ := d["storeSpecificId"].(string)
			if id == "" {
				id, _ = d["id"].(string)
			}
			p := map[string]any{"storeSpecificId": id, "metadata": map[string]any{
				"localizedPriceString": "", "localizedTitle": id, "localizedDescription": "",
				"isoCurrencyCode": "USD", "localizedPrice": 0}}
			// owned: a non-consumable (type 1, or the name), as restored
			if t := fmt.Sprint(d["type"]); t == "1" || t == "NonConsumable" {
				tx := "hopper." + id
				p["receipt"] = iapReceipt(pkg(c), id, tx)
				p["transactionId"] = tx
			}
			out = append(out, p)
		}
		b, _ := json.Marshal(out)
		reply(c, "OnProductsRetrieved", "(Ljava/lang/String;)V", string(b))
		return 0
	}
	// Purchase(id, developer payload): it succeeds
	jm[iapPlay+".Purchase(Ljava/lang/String;Ljava/lang/String;)V"] = func(c *jcall) uint64 {
		id := c.Str(0)
		tx := "hopper." + id
		reply(c, "OnPurchaseSucceeded", "(Ljava/lang/String;Ljava/lang/String;Ljava/lang/String;)V", id, iapReceipt(pkg(c), id, tx), tx)
		return 0
	}
}
