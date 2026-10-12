import type { Metadata } from "next";

import DocPage, { type DocSection } from "@/components/marketing/doc-page";

export const metadata: Metadata = {
  title: "Pricing",
  description:
    "Breno is paid for with coins, not a subscription. What the packs cost in dollars and in naira, what each operation spends, and everything that stays free.",
};

/**
 * `/pricing`.
 *
 * Every number on this page is read from the code that charges them
 * (`apps/api/internal/billing/packs.go` for the packs and the VAT rule,
 * `apps/api/internal/application/platform/platform_service.go` for the starter
 * grant) rather than from a marketing brief. That is the only reason it is
 * safe to publish at all: a price written from memory is a promise the product
 * does not have to keep.
 *
 * The one thing deliberately absent is a "contact sales" tier and an enterprise
 * story. Breno has no seat-based plan and no negotiated pricing — ADR-014
 * records that it is paid for in coins instead of per-seat subscriptions — and
 * inventing an enterprise tier to make the page look complete would be exactly
 * the fake surface AGENTS.md §3 forbids.
 */

const USD_PACKS = [
  { coins: "500", price: "US$5", unit: "US$0.010 per coin" },
  { coins: "2,000", price: "US$20", unit: "US$0.010 per coin" },
  { coins: "5,000", price: "US$50", unit: "US$0.010 per coin" },
  { coins: "10,000", price: "US$100", unit: "US$0.010 per coin" },
];

const NGN_PACKS = [
  { coins: "500", price: "₦4,500", unit: "₦9.00 per coin" },
  { coins: "2,000", price: "₦16,000", unit: "₦8.00 per coin" },
  { coins: "5,000", price: "₦38,000", unit: "₦7.60 per coin" },
];

const RATE_CARD = [
  {
    operation: "Reading, searching, and viewing what the workspace already holds",
    cost: "Free — using what you own is never charged",
  },
  { operation: "Asking a question in chat", cost: "1 coin, plus model cost above a threshold" },
  { operation: "Adding a document", cost: "1 coin per page started" },
  {
    operation: "Anything else that spends a model call",
    cost: "The model's cost plus a margin, shown before it runs",
  },
];

const SECTIONS: DocSection[] = [
  { id: "naira", title: "Paying in naira" },
  { id: "what-coins-buy", title: "What a coin buys" },
  { id: "starter", title: "The first hundred coins" },
  { id: "questions", title: "Questions this raises" },
  { id: "refunds", title: "Refunds" },
];

export default function PricingPage() {
  return (
    <DocPage
      label="Pricing"
      title="You pay for what you use, and nothing you already own."
      lede="Breno is not sold by subscription and not sold by the seat. A workspace holds coins and spends them on the operations that cost something to run — asking a question, or putting a document in. Reading, searching and viewing stay free, because charging somebody to open their own filing cabinet is not a business model."
      sections={SECTIONS}
      wide
    >
      <div className="packs">
        {USD_PACKS.map((pack) => (
          <div className="pack" key={pack.coins}>
            <span className="pack__coins">{pack.coins} coins</span>
            <span className="pack__unit">{pack.unit}</span>
            <span className="pack__price">{pack.price}</span>
            <span className="pack__rail">Card, via Stripe</span>
          </div>
        ))}
      </div>
      <p>
        Dollar packs are a straight one cent per coin. They are bought by card through Stripe, which
        is the rail most cards outside Nigeria use.
      </p>

      <h2 id="naira">Paying in naira</h2>
      <p>
        International card processing for Nigerian cards is unreliable, so there is a second rail
        rather than a second price for the same thing. Paystack takes naira, and the naira packs are
        priced as a cheaper product rather than as a conversion of the dollar ones — a straight
        conversion of US$5 lands near ₦7,000, and these do not.
      </p>
      <div className="packs">
        {NGN_PACKS.map((pack) => (
          <div className="pack" key={pack.coins}>
            <span className="pack__coins">{pack.coins} coins</span>
            <span className="pack__unit">{pack.unit}</span>
            <span className="pack__price">{pack.price}</span>
            <span className="pack__rail">Paystack · +7.5% VAT at checkout</span>
          </div>
        ))}
      </div>
      <p>
        VAT is added as its own line when you pay and is never folded silently into the price shown
        here. It applies to the naira rail only.
      </p>

      <h2 id="what-coins-buy">What a coin buys</h2>
      <table>
        <thead>
          <tr>
            <th>Operation</th>
            <th>Cost</th>
          </tr>
        </thead>
        <tbody>
          {RATE_CARD.map((row) => (
            <tr key={row.operation}>
              <td>{row.operation}</td>
              <td>{row.cost}</td>
            </tr>
          ))}
        </tbody>
      </table>
      <p>
        A request the wallet cannot cover is refused before it runs, so an empty balance never turns
        into a charge you did not agree to. The rate card is expected to be tuned once there is real
        cost data behind it; anything that changes will change before it runs, not after.
      </p>

      <h2 id="starter">The first hundred coins are on us</h2>
      <p>
        Every new workspace is granted <strong>100 coins</strong> — one dollar&rsquo;s worth — when
        it is created. No card, no trial expiry, no commitment. It is enough to put real material
        in and find out whether this is the thing you were looking for, which is the only honest way
        to sell a memory product.
      </p>
      <p>
        Coins never expire, and they are not tied to a billing period that resets. What you buy
        stays in the wallet until it is spent.
      </p>

      <h2 id="questions">The questions this page usually raises</h2>
      <p>
        <strong>Is there a free plan?</strong> There is a free grant rather than a free tier: 100
        coins to start, and then reading, searching and viewing stay free forever. On a workspace
        that only reads what it already holds, that is a free product.
      </p>
      <p>
        <strong>What happens when the coins run out?</strong> The operations that cost something
        stop, with a clear message and a link to top up. Everything free keeps working, and nothing
        is charged retroactively — a request that cannot be paid for is refused before it starts.
      </p>
      <p>
        <strong>Can I self-host instead?</strong> Yes. Breno is software that can be run on your own
        infrastructure, and an instance you operate pays for nothing but the model provider it is
        configured with — or nothing at all, with a model running on your own hardware.
      </p>
      <p>
        <strong>Can prices change?</strong> Yes, and the rate card is explicitly expected to be
        tuned once there is real cost data behind it. A change applies to what you buy or spend
        after it takes effect. Coins already in a wallet keep the value they were bought at.
      </p>

      <h2 id="refunds">Refunds</h2>
      <p>
        Coins are a prepaid credit for using the service, not a currency or a deposit, and they do
        not transfer between workspaces. Purchases are refundable where the law requires it and
        where the coins have not been spent. Write to the contact in the{" "}
        <a href="/terms">terms</a>, or ask inside the product.
      </p>
    </DocPage>
  );
}
