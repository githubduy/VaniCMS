@shop @coupons
Feature: Coupons and shipping fees (WooCommerce and PrestaShop parity: coupon and shipping)

  Background:
    Given an empty data folder
    And VaniCMS starts with the shop plugin
    And setup is completed
    And the shop has the product "T-shirt" priced "199000" with sizes "S, M" and stock 9
    And the store is published

  Scenario: A percentage coupon takes off part of the products, and the shipping fee still applies below the threshold
    Given the store charges shipping of "30000" free from "500000"
    And the owner adds the percent coupon "SPRING10" worth "10"
    When a visitor adds 2 of "T-shirt" size "M" to the cart
    And the visitor checks out as "Minh" phone "0905123456" address "Hue" paying "cod" with the coupon "SPRING10"
    Then the visitor sees the order page containing "Coupon SPRING10"
    And the order total is "388,200 ₫"

  Scenario: Coupon codes are not case sensitive
    Given the owner adds the percent coupon "SPRING10" worth "10"
    When a visitor adds 1 of "T-shirt" size "S" to the cart
    And the visitor checks out as "Minh" phone "0905123456" address "Hue" paying "cod" with the coupon "spring10"
    Then the visitor sees the order page containing "Coupon SPRING10"

  Scenario: Shipping is free once the products reach the threshold
    Given the store charges shipping of "30000" free from "500000"
    When a visitor adds 3 of "T-shirt" size "M" to the cart
    And the visitor checks out as "Minh" phone "0905123456" address "Hue" paying "cod"
    Then the order total is "597,000 ₫"

  Scenario: An expired coupon is refused
    Given the owner adds the fixed coupon "OLD" worth "20000" expiring "2020-01-01"
    When a visitor adds 1 of "T-shirt" size "S" to the cart
    And the visitor checks out as "Minh" phone "0905123456" address "Hue" paying "cod" with the coupon "OLD"
    Then the checkout refuses the order with "That coupon has expired."

  Scenario: A coupon can be used only as many times as its limit
    Given the owner adds the fixed coupon "ONCE" worth "20000" usable 1 time
    When a visitor adds 1 of "T-shirt" size "S" to the cart
    And the visitor checks out as "Minh" phone "0905123456" address "Hue" paying "cod" with the coupon "ONCE"
    And a visitor adds 1 of "T-shirt" size "S" to the cart
    And the visitor checks out as "An" phone "0905123457" address "Hue" paying "cod" with the coupon "ONCE"
    Then the checkout refuses the order with "That coupon has been used up."

  Scenario: An unknown code is refused
    When a visitor adds 1 of "T-shirt" size "S" to the cart
    And the visitor checks out as "Minh" phone "0905123456" address "Hue" paying "cod" with the coupon "NOPE"
    Then the checkout refuses the order with "That coupon code does not exist."
