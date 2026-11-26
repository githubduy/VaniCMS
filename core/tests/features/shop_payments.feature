@shop @payments
Feature: Card and PayPal payments (Stripe Checkout and PayPal Orders, taken by the Payments plugin)

  Background:
    Given an empty data folder
    And VaniCMS starts with the shop plugin
    And setup is completed
    And the shop has the product "T-shirt" priced "199000" with sizes "S, M" and stock 5
    And the store is published

  Scenario: Card is not offered until a Stripe key is set
    When a visitor adds 1 of "T-shirt" size "S" to the cart
    Then the checkout page does not offer "Card (Visa, Mastercard)"

  Scenario: A card order shows the pay button until the payment is confirmed
    Given the store takes cards with the Stripe key "sk_test_123" and webhook secret "whsec_test"
    When a visitor adds 1 of "T-shirt" size "S" to the cart
    And the visitor checks out as "Minh" phone "0905123456" address "Hue" paying "card"
    Then the visitor sees the order page containing "Pay now"

  Scenario: A signed confirmation from Stripe marks the order paid
    Given the store takes cards with the Stripe key "sk_test_123" and webhook secret "whsec_test"
    When a visitor adds 1 of "T-shirt" size "S" to the cart
    And the visitor checks out as "Minh" phone "0905123456" address "Hue" paying "card"
    And Stripe confirms the payment of the order signed with "whsec_test"
    Then the webhook answers 200
    And the visitor sees the order page containing "Paid"
    And the visitor sees the order page without "Pay now"

  Scenario: A confirmation with the wrong signature is refused and changes nothing
    Given the store takes cards with the Stripe key "sk_test_123" and webhook secret "whsec_test"
    When a visitor adds 1 of "T-shirt" size "S" to the cart
    And the visitor checks out as "Minh" phone "0905123456" address "Hue" paying "card"
    And Stripe confirms the payment of the order signed with "whsec_forged"
    Then the webhook answers 400
    And the visitor sees the order page containing "Pay now"

  Scenario: A failed payment does not mark the order paid
    Given the store takes cards with the Stripe key "sk_test_123" and webhook secret "whsec_test"
    When a visitor adds 1 of "T-shirt" size "S" to the cart
    And the visitor checks out as "Minh" phone "0905123456" address "Hue" paying "card"
    And Stripe sends a failed payment for the order signed with "whsec_test"
    Then the webhook answers 200
    And the visitor sees the order page containing "Pay now"

  Scenario: The owner sets up cards, and the saved Stripe key is never shown again
    Given the store takes cards with the Stripe key "sk_test_123" and webhook secret "whsec_test"
    Then the owner's payment settings show "Stripe secret key"
    And the owner's payment settings do not show "sk_test_123"
