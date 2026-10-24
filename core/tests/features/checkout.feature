@shop @checkout
Feature: Cart, checkout and orders (journey 03:30 → 04:20)

  Background:
    Given an empty data folder
    And VaniCMS starts with the shop plugin
    And setup is completed
    And the shop has the product "T-shirt" priced "199000" with sizes "S, M" and stock 5
    And the store is published

  Scenario: A visitor orders with cash on delivery, without an account and without JavaScript
    When a visitor adds 2 of "T-shirt" size "M" to the cart
    And the visitor checks out as "Minh" phone "0905123456" address "12 Le Duan, Da Nang" paying "cod"
    Then the visitor sees the order page containing "Cash on delivery"
    And the order total is "398,000 ₫"
    And the stock of "T-shirt" size "M" is 3
    And the owner sees 1 new order in the admin

  Scenario: Bank transfer in Vietnam shows a VietQR code
    Given the store pays by bank transfer to bank "970436" account "0011001234567" holder "NGUYEN VAN A"
    When a visitor adds 1 of "T-shirt" size "S" to the cart
    And the visitor checks out as "Minh" phone "0905123456" address "Hue" paying "bank"
    Then the visitor sees the order page containing "0011001234567"
    And the order QR code is a PNG image

  Scenario: Ordering more than the stock is refused
    When a visitor adds 9 of "T-shirt" size "S" to the cart
    And the visitor checks out as "Minh" phone "0905123456" address "Hue" paying "cod"
    Then the response status is 409

  Scenario: Cancelling an order puts the stock back
    When a visitor adds 2 of "T-shirt" size "M" to the cart
    And the visitor checks out as "Minh" phone "0905123456" address "Hue" paying "cod"
    And the owner sets the order status to "cancelled"
    Then the stock of "T-shirt" size "M" is 5

  Scenario: Another visitor cannot open someone else's order
    When a visitor adds 1 of "T-shirt" size "S" to the cart
    And the visitor checks out as "Minh" phone "0905123456" address "Hue" paying "cod"
    Then another visitor opening the order without its link gets 404

  Scenario: The owner switches the store currency
    Given the store currency is "USD"
    Then GET "/shop" returns 200 containing "$1,990.00"
