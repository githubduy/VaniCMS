@shop @specs
Feature: Parts: product code, unit of sale and spec sheet

  Background:
    Given an empty data folder
    And VaniCMS starts with the shop plugin
    And setup is completed
    And the owner adds the part "Steel Bolt" with code "BLT-M8" sold per "pc" priced "45000" and the specs "Thread: M8; Material: stainless steel"
    And the store is published

  Scenario: A part page shows its code, unit and spec sheet
    Then GET "/shop/steel-bolt" returns 200 containing "BLT-M8"
    And GET "/shop/steel-bolt" returns 200 containing "/ pc"
    And GET "/shop/steel-bolt" returns 200 containing "<dt>Thread</dt><dd>M8</dd>"

  Scenario: A part without a photo shows its code on its tile in the shop
    Then GET "/shop" returns 200 containing "noimg"
    And GET "/shop" returns 200 containing "BLT-M8"

  Scenario: A part page links to a quote request in customer care
    Then GET "/shop/steel-bolt" returns 200 containing "/ho-tro/lien-he?product=Steel"
    And GET "/shop/steel-bolt" returns 200 containing "Ask for a quote"
