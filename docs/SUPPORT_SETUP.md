<!-- Copyright 2026 Khan Waseem · SPDX-License-Identifier: Apache-2.0 -->
# Support payments setup (maintainer guide)

The app's **Support** page (`web/support.html`, opened by the heart button in the header) reads its payment options from **`web/support.json`**. An option with an empty link stays hidden, so you can add payment methods one at a time. Change the file, open a pull request, and the next release and website deploy include it.

```json
{
  "upi": { "id": "khan.1296@superyes", "payee": "Khan Waseem", "note": "Support EVTX Log Viewer" },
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
