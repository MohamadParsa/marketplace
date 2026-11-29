# language: en
# Source: docs/delivery/seller-review-2026-11-29/README.md
# Planning scenarios only; no Gherkin runner has executed this package.
@planning @seller-review
Feature: Seller review corrections and approved publication controls

  @FEAT-SREV-01-AC01 @FEAT-SREV-01-AC02
  Scenario: New seller product and variant await administrator review
    Given a seller belongs only to store A with allowed category X
    When the seller creates and submits a new product and variant in X
    Then neither is publicly purchasable before administrator approval
    And approval connects them to the shared catalog without duplicating an existing identity

  @FEAT-SREV-01-AC03 @FEAT-SREV-01-AC04
  Scenario: Catalog tabs and parent category preserve store scope
    Given stores A and B have different permitted category branches
    When seller A opens My Offers or filters Allowed Catalog by a parent category
    Then only own offers or eligible shared products in permitted descendants are returned
    And direct requests and exports do not expose private store B data
    And storefront PLP aggregation policy remains unchanged

  @FEAT-SREV-02-AC02 @FEAT-SREV-02-AC03
  Scenario: Price reference excludes own store and discounted final prices
    Given other stores have active purchasable base prices 90 and 110 for the same variant
    And store A has another offer which must not enter its own reference
    And an inactive offer and another variant must not enter the reference
    When store A submits a price with a positive ten percent tolerance
    Then the reference mean is 100 and inclusive permitted boundaries are 90 and 110
    And an outside price requires administrator approval

  @FEAT-SREV-02-AC04
  Scenario Outline: Zero price tolerance overrides first price review
    Given no other store has a reference offer for the variant
    When the seller submits its first valid price with tolerance <tolerance>
    Then price review is <review>
    And new product content review remains independently required
    Examples:
      | tolerance | review       |
      | 0         | not required |
      | positive  | required     |

  @FEAT-SREV-02-AC05 @FEAT-SREV-02-AC06
  Scenario Outline: Seller discount approval threshold is independent of coupons
    Given an administrator configured seller discount tolerance <limit>
    When the seller discounts only its own offer by <discount>
    Then discount review is <review>
    And the seller bears the discount cost
    And coupon authoring remains administrator only
    Examples:
      | limit | discount | review       |
      | 2     | 2        | not required |
      | 2     | 3        | required     |
      | 0     | 3        | not required |

  @FEAT-SREV-02-AC07 @FEAT-SREV-02-AC08
  Scenario: Pending publication does not replace the approved offer
    Given an offer has an approved effective price and a pending replacement
    When an administrator rejects or submits a stale approval command
    Then the current approved version remains effective
    And audit history records the result without duplicate publication

  @FEAT-SREV-03-AC03 @FEAT-SREV-03-AC04
  Scenario: Coupon allocates only to the permitted store and target
    Given a basket contains stores A and B
    And an administrator coupon is limited to A and a compatible sales method
    When checkout evaluates its item or shipping target
    Then only eligible A item amounts or A shipping enter its base and allocation
    And store B receives no coupon allocation

  @FEAT-SREV-03-AC06
  Scenario: Full wallet payment does not qualify for a gateway restricted coupon
    Given a coupon requires actual use of gateway G
    When the buyer pays the entire purchase from existing wallet credit
    Then the coupon is ineligible
    And selecting a gateway label or a previous wallet topup does not satisfy the restriction

  @FEAT-SREV-04-AC01 @FEAT-SREV-04-AC02 @FEAT-SREV-04-AC03
  Scenario: Delivery permission can be granted and revoked per store
    Given seller A has an independently granted delivery confirmation permission only in A
    When the seller confirms all dispatched items with a reason and explicit confirmation
    Then only the own shipment can be delivered
    And revoking the permission prevents the next request even with the form still open

  @FEAT-SREV-04-AC05
  Scenario: A mixed purchase completes after all remaining shipments
    Given a paid purchase has shipments in stores A and B
    When an authorized seller or administrator delivers only shipment A
    Then the parent purchase remains processing while B is outstanding
    And delivering B can complete the parent without duplicate financial effects

  @FEAT-SREV-05-AC01 @FEAT-SREV-05-AC04
  Scenario: Optional gold policy restricts only voluntary predispatch withdrawal
    Given an administrator enabled a resolved gold cancellation policy
    When the buyer attempts voluntary withdrawal before dispatch
    Then the restriction is enforced according to the order policy snapshot
    And defect return requests and store nonsupply and authorized team handling remain available

  @FEAT-SREV-06-AC01 @FEAT-SREV-06-AC02
  Scenario: New shipment receives configured identifier policy
    Given post and courier fixtures have explicit tracking and delivery identifier settings
    When new shipments are placed
    Then each snapshots the correct required identifier type
    And a new shipment is not mislabeled as legacy
    And an identifier alone never confirms receipt

  @FEAT-SREV-06-AC03 @FEAT-SREV-06-AC05
  Scenario: Pending shipping revision preserves the effective checkout method
    Given a store has a valid public inherited or previously approved private method
    When the seller submits a private shipping draft for review
    Then the still effective method remains available according to its valid conditions
    And the panel distinguishes proposed and effective versions

  @FEAT-SREV-07-AC01 @FEAT-SREV-07-AC03 @FEAT-SREV-07-AC05
  Scenario: Order identity media and structured address remain readable
    Given an order and a structured address contain valid legacy or current data
    When seller and customer order screens render
    Then collapsed seller cards identify the order and store
    And item thumbnails or meaningful fallbacks and Persian display numbers are readable
    And plaque and unit are not duplicated in the address display

  @FEAT-SREV-08-AC01 @FEAT-SREV-08-AC03 @FEAT-SREV-08-AC05
  Scenario: Rapid two store basket changes cannot place a stale partial quote
    Given two additions have delayed or reordered responses
    When the buyer rapidly navigates to checkout
    Then basket and quote versions must agree before final submission
    And the observed transient mismatch is investigated without claiming an unproven fix

  @FEAT-SREV-09-AC01 @FEAT-SREV-09-AC06 @FEAT-SREV-09-AC07
  Scenario: Final guides follow integrated acceptance and contain sanitized screenshots
    Given all eight correction issues have been resolved or explicitly dispositioned
    When the final two seller three purchase scenario is verified
    Then separate complete seller and administrator guides use the final interface
    And local HTML assets and optional verified PDF can be followed without development tools
    And no credentials or actual customer data are published
