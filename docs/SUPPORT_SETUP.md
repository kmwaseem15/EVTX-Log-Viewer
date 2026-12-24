<!-- Copyright 2026 Khan Waseem · SPDX-License-Identifier: Apache-2.0 -->
# Support payments setup (maintainer guide)

The app's **Support** page (`web/support.html`, opened by the heart button in the header) reads its payment options from **`web/support.json`**. An option with an empty link stays hidden, so you can add payment methods one at a time. 

To change anything:

1. Edit `web/support.json`. The UPI ID `name@bank` is stored in two parts, so address harvesters don't pick it up.
2. Run `pip install segno pillow && python3 docs/build_support.py`. It pins the new details and redraws the README's QR code.
3. **Scan `docs/images/support-upi.png` with your own phone** and check the name and UPI ID it shows.
4. Open a pull request. The next release and website deploy include it.

```json
{
  "upi": { "user": "name", "handle": "bank", "payee": "Khan Waseem", "note": "Support EVTX Log Viewer" },
  "razorpay": "https://razorpay.me/@yourhandle",
  "paypal": "https://paypal.me/yourname",
  "amountsINR": [99, 249, 499, 999],
  "amountsUSD": [3, 5, 10, 25]
}
```

- **UPI** is live now. The QR code and the phone "Open UPI app" button are generated in the page from the UPI ID; no outside service is involved. UPI apps show payers the name registered to the UPI ID.
- **Razorpay** takes any `https://` link: a Payment Page (`https://pages.razorpay.com/…`) or a payment handle (`https://razorpay.me/@…`).
- **PayPal** takes a PayPal.me link. The amount buttons add the amount to the link (for example `/5USD`).

## Razorpay: before you apply

Razorpay checks your website during onboarding (KYC). The project already has the pages it usually looks for:

| Razorpay asks for | Use |
|---|---|
| Terms and conditions | `terms.html` (web edition) or TERMS.md on GitHub |
| Privacy policy | `privacy.html` / PRIVACY.md |
| Refund and cancellation policy | `donations.html` / DONATIONS.md |
| Shipping and delivery policy | `donations.html#6-delivery-and-shipping` ("nothing is shipped") |
| Contact us | the contact sections of the Terms and the Donation & Refund Policy |

Razorpay may also ask for a postal address on the contact page and for PAN and bank details. Add an address to section 19 of the Terms and section 8 of the Donation & Refund Policy if they require it. Choose the "individual / not registered" business type, and describe the activity as voluntary contributions for an open-source software project.

## PayPal

Create a personal or business PayPal account in India, link your bank account, and claim a PayPal.me link. PayPal in India accepts payments from abroad only; Indian supporters use UPI or Razorpay.

## Tax and records

Keep payment records for as long as Indian tax law requires (the Privacy Policy says up to 8 years). Gifts from people who aren't relatives can be taxable income above a yearly threshold. Ask a chartered accountant how to report them, and whether you need a purpose code for payments from abroad.

## How the details are protected

| Risk | Protection |
|---|---|
| Someone's pull request swaps the UPI ID or a payment link | The *Payment and policy guard* check fails for everyone except the maintainer; `CODEOWNERS` asks for your review |
| `support.json` is changed in a copy or on the website | The Support page compares it with the SHA-256 pinned in `support.js`. If they differ, it hides every payment option and warns the visitor |
| A mistake while editing | `repo_test.go` fails CI and the release until `docs/build_support.py` has been run |
| Fake collect requests or "support" messages | The Support page and README say the project never sends them |
| Address harvesting | The UPI ID and e-mail address are not stored as plain addresses in current files (`repo_test.go` checks this) |

These steps stop tampering with the official project and make accidents obvious. They can't stop someone from publishing their own modified copy; report those as described in [TRADEMARKS.md](../TRADEMARKS.md). Both addresses were in plain text in the repository before version 4.5.0, so they stay visible in its history.
